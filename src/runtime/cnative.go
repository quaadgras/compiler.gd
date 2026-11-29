// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && amd64

package runtime

import (
	"internal/abi"
	"unsafe"
)

// Calls of native code, as the platform's calling convention has them
// (the System V ABI), with no C compiler and no runtime/cgo: what a
// function that dlsym gave is called by (internal/c23).
//
// The call is made as a system call is: the M's P is let go while the
// native code runs, which may block (a library's main loop waits in
// poll), and the goroutine's stack is not moved meanwhile. The native
// code runs on a stack of its own, cNativeStackSize bytes for each M,
// made the first time that the M calls native code: the M's system
// stack is a few KB, and native code (a graphics driver) wants what a
// thread of C's has.
//
// The pointers of the program's that an argument holds are words here
// (cNativeFrame.ints): what the caller passes must stay alive until the
// call returns, as with cgo.

// cNativeStackSize is the size of the stack that native code runs on.
const cNativeStackSize = 8 << 20

// A cNativeFrame is a call of native code: the arguments in the
// registers that the convention passes them in, those that it passes on
// the stack, and the results.
type cNativeFrame struct {
	fn       uintptr     // what is called
	ints     [6]uintptr  // RDI, RSI, RDX, RCX, R8, R9
	floats   [8]uint64   // XMM0-XMM7, their low eight bytes
	nfloat   uintptr     // AL: how many vector registers a variadic callee is given
	stackp   *uintptr    // the arguments of the stack, the first at the lowest address
	nstack   uintptr     // how many there are
	stacktop uintptr     // the top of the native stack (c23NativeCall's)
	r0, r1   uintptr     // RAX, RDX
	f0, f1   uint64      // XMM0, XMM1
}

// cNativeTramp is the call itself (cnative_amd64.s): asmcgocall calls it
// on the M's system stack with the frame as its argument, as C would.
func cNativeTramp()

// c23NativeCall makes the call f describes.
//
//go:linkname c23NativeCall
func c23NativeCall(f *cNativeFrame) {
	mp := getg().m
	if mp.cNativeStack == 0 {
		systemstack(func() {
			mp.cNativeStack = cNativeStackAlloc()
		})
	}
	f.stacktop = mp.cNativeStack
	entersyscall()
	osPreemptExtEnter(mp)
	asmcgocall(unsafe.Pointer(abi.FuncPCABI0(cNativeTramp)), unsafe.Pointer(f))
	osPreemptExtExit(mp)
	exitsyscall()
}

// cNativeStackAlloc returns the top of a new native stack, below which
// a page faults.
func cNativeStackAlloc() uintptr {
	p := sysAllocOS(cNativeStackSize, "native stack")
	if p == nil {
		throw("runtime: cannot allocate a stack for native code")
	}
	sysFaultOS(p, physPageSize)
	return uintptr(p) + cNativeStackSize
}
