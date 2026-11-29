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
