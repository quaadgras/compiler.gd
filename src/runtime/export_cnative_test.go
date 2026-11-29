// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && amd64

package runtime

import (
	"math"
	"unsafe"
)

// CNativeCall calls the native function at fn (cnative.go).
func CNativeCall(fn uintptr, ints []uintptr, floats []float64, stack []uintptr, nfloat uintptr) (r0, r1 uintptr, f0 float64) {
	var f cNativeFrame
	f.fn = fn
	copy(f.ints[:], ints)
	for i, x := range floats {
		f.floats[i] = math.Float64bits(x)
	}
	if len(stack) > 0 {
		f.stackp = &stack[0]
		f.nstack = uintptr(len(stack))
	}
	f.nfloat = nfloat
	c23NativeCall(&f)
	KeepAlive(stack)
	return f.r0, f.r1, math.Float64frombits(f.f0)
}

// JITCode returns where code is, executable.
func JITCode(code []byte) uintptr {
	n := alignUp(uintptr(len(code)), physPageSize)
	p, err := mmap(nil, n, _PROT_READ|_PROT_WRITE, _MAP_ANON|_MAP_PRIVATE, -1, 0)
	if err != 0 {
		panic("mmap")
	}
	copy(unsafe.Slice((*byte)(p), len(code)), code)
	if r, _ := mprotect(p, n, _PROT_READ|_PROT_EXEC); r != 0 {
		panic("mprotect")
	}
	return uintptr(p)
}

// VDSOClockGettime is the address of the vDSO's clock_gettime.
func VDSOClockGettime() uintptr { return vdsoClockgettimeSym }

func cdlCString(s string) *byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

// Dlopen is dlopen of the borrowed loader (cdl.go).
func Dlopen(path string, mode int32) uintptr { return c23Dlopen(cdlCString(path), mode) }

// Dlsym is dlsym.
func Dlsym(h uintptr, name string) uintptr { return c23Dlsym(h, cdlCString(name)) }

// Dlerror is dlerror, as a Go string.
func Dlerror() string { return GoStringAt(uintptr(unsafe.Pointer(c23Dlerror()))) }

// GoStringAt is the C string at p.
func GoStringAt(p uintptr) string {
	if p == 0 {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Pointer(p + uintptr(n))) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(unsafe.Pointer(p)), n))
}

// CallForeign calls fn, of a library that Dlopen loaded.
func CallForeign(fn uintptr, ints ...uintptr) uintptr {
	var f cNativeFrame
	f.fn = fn
	copy(f.ints[:], ints)
	f.foreign = 1
	c23NativeCall(&f)
	return f.r0
}

// NativeMapping maps pages bytes of native memory (not the runtime's)
// with a page that cannot be read on either side, and returns the first
// byte after the one before.
func NativeMapping(pages uintptr) (p unsafe.Pointer, pageSize uintptr) {
	n := (pages + 2) * physPageSize
	q, err := mmap(nil, n, _PROT_READ|_PROT_WRITE, _MAP_ANON|_MAP_PRIVATE, -1, 0)
	if err != 0 {
		panic("mmap")
	}
	mprotect(q, physPageSize, _PROT_NONE)
	mprotect(unsafe.Add(q, n-physPageSize), physPageSize, _PROT_NONE)
	return unsafe.Add(q, physPageSize), physPageSize
}

// C23Extent is c23Extent (cextent.go).
func C23Extent(p unsafe.Pointer) (before, after uintptr, ok bool) { return c23Extent(p) }

// CNewCallback returns an entry point by which native code calls fn
// with its integer arguments, which returns the integer result. (The
// test's handler: in a program of cmd/cc's, internal/c23's.)
func CNewCallback(fn func(ints [6]uintptr) uintptr) uintptr {
	lock(&testCallbacks.lock)
	defer unlock(&testCallbacks.lock)
	if testCallbacks.fns == nil {
		testCallbacks.fns = map[uint32]func([6]uintptr) uintptr{}
		c23SetCallbackHandler(testCallback)
	}
	id, p := c23NewCallback()
	testCallbacks.fns[id] = fn
	return p
}

var testCallbacks struct {
	lock mutex
	fns  map[uint32]func(ints [6]uintptr) uintptr
}

func testCallback(frame unsafe.Pointer) {
	f := (*cNativeCallbackFrame)(frame)
	lock(&testCallbacks.lock)
	fn := testCallbacks.fns[uint32(f.ctxt)]
	unlock(&testCallbacks.lock)
	f.r0 = fn(f.ints)
}
