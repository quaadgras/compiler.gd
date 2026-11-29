// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && amd64

package runtime_test

import (
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// sum16 is long f(long a, b, c, d, e, f, double x0..x7, long s1, long s2):
// the sum of all of them, the doubles' truncated.
var sum16 = []byte{
	0x48, 0x89, 0xf8, // mov rax, rdi
	0x48, 0x01, 0xf0, // add rax, rsi
	0x48, 0x01, 0xd0, // add rax, rdx
	0x48, 0x01, 0xc8, // add rax, rcx
	0x4c, 0x01, 0xc0, // add rax, r8
	0x4c, 0x01, 0xc8, // add rax, r9
	0x48, 0x03, 0x44, 0x24, 0x08, // add rax, [rsp+8]
	0x48, 0x03, 0x44, 0x24, 0x10, // add rax, [rsp+16]
	0xf2, 0x0f, 0x58, 0xc1, // addsd xmm0, xmm1
	0xf2, 0x0f, 0x58, 0xc2, // addsd xmm0, xmm2
	0xf2, 0x0f, 0x58, 0xc3, // addsd xmm0, xmm3
	0xf2, 0x0f, 0x58, 0xc4, // addsd xmm0, xmm4
	0xf2, 0x0f, 0x58, 0xc5, // addsd xmm0, xmm5
	0xf2, 0x0f, 0x58, 0xc6, // addsd xmm0, xmm6
	0xf2, 0x0f, 0x58, 0xc7, // addsd xmm0, xmm7
	0xf2, 0x48, 0x0f, 0x2c, 0xc8, // cvttsd2si rcx, xmm0
	0x48, 0x01, 0xc8, // add rax, rcx
	0xc3, // ret
}

// deepStack is long f(void): it uses a megabyte of stack.
var deepStack = []byte{
	0x48, 0x81, 0xec, 0x00, 0x00, 0x10, 0x00, // sub rsp, 0x100000
	0x48, 0xc7, 0x04, 0x24, 0x2a, 0x00, 0x00, 0x00, // mov qword [rsp], 42
	0x48, 0x8b, 0x04, 0x24, // mov rax, [rsp]
	0x48, 0x81, 0xc4, 0x00, 0x00, 0x10, 0x00, // add rsp, 0x100000
	0xc3, // ret
}

func TestCNativeCallArgs(t *testing.T) {
	fn := runtime.JITCode(sum16)
	r, _, _ := runtime.CNativeCall(fn, []uintptr{1, 2, 3, 4, 5, 6}, []float64{0.5, 0.5, 1, 1, 2, 2, 3, 3}, []uintptr{1000, 20000}, 0)
	if want := uintptr(1 + 2 + 3 + 4 + 5 + 6 + 1000 + 20000 + 13); r != want {
		t.Fatalf("sum16 = %d, want %d", r, want)
	}
}

func TestCNativeCallStack(t *testing.T) {
	fn := runtime.JITCode(deepStack)
	if r, _, _ := runtime.CNativeCall(fn, nil, nil, nil, 0); r != 42 {
		t.Fatalf("deepStack = %d, want 42", r)
	}
}

func TestCNativeCallVDSO(t *testing.T) {
	fn := runtime.VDSOClockGettime()
	if fn == 0 {
		t.Skip("no vDSO clock_gettime")
	}
	var ts [2]int64 // struct timespec
	before := time.Now().Unix()
	r, _, _ := runtime.CNativeCall(fn, []uintptr{0 /* CLOCK_REALTIME */, uintptr(unsafe.Pointer(&ts))}, nil, nil, 0)
	runtime.KeepAlive(&ts)
	if r != 0 || ts[0] < before-1 || ts[0] > time.Now().Unix()+1 {
		t.Fatalf("clock_gettime = %d, %v; want 0 and about %d", r, ts, before)
	}
}

func TestCNativeCallConcurrent(t *testing.T) {
	fn := runtime.JITCode(sum16)
	deepFn := runtime.JITCode(deepStack)
	var wg sync.WaitGroup
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func(g uintptr) {
			defer wg.Done()
			for i := uintptr(0); i < 2000; i++ {
				r, _, _ := runtime.CNativeCall(fn, []uintptr{g, i, 0, 0, 0, 0}, nil, []uintptr{1, 1}, 0)
				if r != g+i+2 {
					t.Errorf("sum16 = %d, want %d", r, g+i+2)
					return
				}
				if i%100 == 0 {
					runtime.CNativeCall(deepFn, nil, nil, nil, 0)
					runtime.GC()
				}
			}
		}(uintptr(g))
	}
	wg.Wait()
}

// TestCNativeExtent: a pointer to native memory is to the bytes of its
// mapping, from where it points on; Go's memory is not native memory.
func TestCNativeExtent(t *testing.T) {
	p, page := runtime.NativeMapping(3)
	for _, off := range []uintptr{0, 1, page + 7, 3*page - 1} {
		_, after, ok := runtime.C23Extent(unsafe.Add(p, off))
		if !ok || after != 3*page-off {
			t.Errorf("at %d of a mapping of %d: after %d, %v; want %d", off, 3*page, after, ok, 3*page-off)
		}
	}
	if _, _, ok := runtime.C23Extent(unsafe.Add(p, -1)); ok {
		t.Errorf("a page that cannot be read is native memory")
	}
	if _, _, ok := runtime.C23Extent(unsafe.Add(p, 3*page)); ok {
		t.Errorf("a page that cannot be read is native memory")
	}
	// Of the heap: a span that is no object of C's is not native memory.
	b := make([]byte, 64)
	if _, after, ok := runtime.C23Extent(unsafe.Pointer(&b[0])); ok && after > 64 {
		t.Errorf("a Go object of 64 bytes has %d", after)
	}
	runtime.KeepAlive(b)
}

// applyCode is, compiled:
//
//	long apply(long (*fn)(long, long), long a, long b) { return fn(a, b) + 1; }
var applyCode = []byte{
	0x48, 0x83, 0xec, 0x08, // sub $8, %rsp
	0x48, 0x89, 0xf8, // mov %rdi, %rax
	0x48, 0x89, 0xf7, // mov %rsi, %rdi
	0x48, 0x89, 0xd6, // mov %rdx, %rsi
	0xff, 0xd0, // call *%rax
	0x48, 0x83, 0xc0, 0x01, // add $1, %rax
	0x48, 0x83, 0xc4, 0x08, // add $8, %rsp
	0xc3, // ret
}

//go:noinline
func growNative(n int) int {
	var pad [256]byte
	if n == 0 {
		return int(pad[0])
	}
	return growNative(n-1) + int(pad[n%256])
}

// TestCNativeCallback: native code calls a function of the program's
// back, on the goroutine, which may grow its stack, collect, and call
// native code that calls back in turn.
func TestCNativeCallback(t *testing.T) {
	apply := runtime.JITCode(applyCode)
	var depth int
	var cb uintptr
	cb = runtime.CNewCallback(func(a [6]uintptr) uintptr {
		growNative(100)
		runtime.GC()
		if depth < 3 {
			depth++
			r, _, _ := runtime.CNativeCall(apply, []uintptr{cb, a[0], a[1]}, nil, nil, 0)
			depth--
			return r
		}
		return a[0] * a[1]
	})
	r, _, _ := runtime.CNativeCall(apply, []uintptr{cb, 6, 7}, nil, nil, 0)
	if r != 6*7+4 {
		t.Errorf("apply(cb, 6, 7) = %d, want %d", r, 6*7+4)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		simple := runtime.CNewCallback(func(a [6]uintptr) uintptr { return a[0] + a[1] })
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if r, _, _ := runtime.CNativeCall(apply, []uintptr{simple, uintptr(i), uintptr(j)}, nil, nil, 0); r != uintptr(i+j+1) {
					t.Errorf("apply(simple, %d, %d) = %d", i, j, r)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// TestCNativeCallbackPanic: a panic in a callback goes on past the call
// of native code that it is in, and the M calls native code again after.
func TestCNativeCallbackPanic(t *testing.T) {
	apply := runtime.JITCode(applyCode)
	var depth int
	var cb uintptr
	cb = runtime.CNewCallback(func(a [6]uintptr) uintptr {
		if depth < int(a[1]) {
			depth++
			r, _, _ := runtime.CNativeCall(apply, []uintptr{cb, a[0], a[1]}, nil, nil, 0)
			return r
		}
		if a[0] == 1 {
			panic("from the callback")
		}
		return 7
	})
	for _, nest := range []uintptr{0, 2} {
		func() {
			defer func() {
				if r := recover(); r != "from the callback" {
					t.Errorf("recovered %v", r)
				}
			}()
			depth = 0
			runtime.CNativeCall(apply, []uintptr{cb, 1, nest}, nil, nil, 0)
		}()
		depth = 0
		if r, _, _ := runtime.CNativeCall(apply, []uintptr{cb, 0, 0}, nil, nil, 0); r != 8 {
			t.Errorf("after a panic (nested %d): %d, want 8", nest, r)
		}
		runtime.GC()
		growNative(200)
	}
}

// TestCNativeCallThread: a goroutine that calls native code stays on its
// thread after (native code's thread variables are the thread's).
func TestCNativeCallThread(t *testing.T) {
	done := make(chan [2]uintptr)
	go func() {
		apply := runtime.JITCode(applyCode)
		tid := func() uintptr { return uintptr(syscall.Gettid()) }
		cb := runtime.CNewCallback(func(a [6]uintptr) uintptr { return 0 })
		runtime.CNativeCall(apply, []uintptr{cb, 0, 0}, nil, nil, 0)
		before := tid()
		for i := 0; i < 100; i++ {
			runtime.Gosched()
			runtime.GC()
		}
		done <- [2]uintptr{before, tid()}
	}()
	if ids := <-done; ids[0] != ids[1] {
		t.Errorf("the goroutine moved from thread %d to %d", ids[0], ids[1])
	}
}
