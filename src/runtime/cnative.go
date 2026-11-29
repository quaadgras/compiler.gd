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
	fn       uintptr    // what is called
	ints     [6]uintptr // RDI, RSI, RDX, RCX, R8, R9
	floats   [8]uint64  // XMM0-XMM7, their low eight bytes
	nfloat   uintptr    // AL: how many vector registers a variadic callee is given
	stackp   *uintptr   // the arguments of the stack, the first at the lowest address
	nstack   uintptr    // how many there are
	stacktop uintptr    // the top of the native stack (c23NativeCall's)
	r0, r1   uintptr    // RAX, RDX
	f0, f1   uint64     // XMM0, XMM1

	// If foreign is set, the callee is of a library that dlopen
	// loaded (cdl.go), whose code wants its libc's thread pointer in
	// FS: the call is made with the M's, tls, and the asynchronous
	// signals blocked, since the handlers find the goroutine by FS.
	// gofs is Go's FS, put back after: 0 if it is what FS holds when
	// the call is made (a program with cgo's, whose FS is its libc's).
	foreign  uintptr
	tls      uintptr
	fixedTLS uintptr // the thread pointer to call with, if not the M's
	gofs     uintptr
	sigblock uint64 // the signals blocked
	sigold   uint64 // the mask before
}

// cNativeTramp is the call itself (cnative_amd64.s): asmcgocall calls it
// on the M's system stack with the frame as its argument, as C would.
func cNativeTramp()

// c23NativeCall makes the call f describes.
//
//go:linkname c23NativeCall
func c23NativeCall(f *cNativeFrame) {
	// What is the M's is looked at with the goroutine kept on it: a
	// goroutine that moved to another M meanwhile would run the call
	// with the other's stack and thread pointers. releasem lets it be
	// preempted again, at entersyscall at the soonest, which is nosplit
	// and keeps it on the M until the call returns.
	if f.foreign != 0 && iscgo {
		// A library of the program's own libc's dlopen
		// (cdl_system.go): its thread pointer is the M's.
		f.foreign = 0
	}
	mp := acquirem()
	if f.foreign != 0 && f.fixedTLS == 0 {
		// The M's thread pointer of the libraries' libc, which
		// getting may block: with the goroutine let go meanwhile,
		// and kept by the M that it is on when it comes back.
		for mp.cForeignTLS == 0 {
			releasem(mp)
			tls := cdlNewTLS()
			mp = acquirem()
			if mp.cForeignTLS == 0 {
				mp.cForeignTLS = tls
			} else {
				cdlPutTLS(tls)
			}
		}
	}
	if mp.cNativeStack == 0 {
		systemstack(func() {
			mp.cNativeStack = cNativeStackAlloc()
		})
	}
	f.stacktop = mp.cNativeStack
	if f.foreign != 0 {
		f.tls = mp.cForeignTLS
		if f.fixedTLS != 0 {
			f.tls = f.fixedTLS
		}
		f.gofs = cdlGoFS(mp)
		f.sigblock = cdlBlocked
	}
	releasem(mp)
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
