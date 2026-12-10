// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build thasm

package runtime

import (
	"internal/abi"
	"internal/goarch"
	"unsafe"
)

// A signal is the engine's call of sigEntry (which osinit gives it), on
// the thread's gsignal stack (which minit gives it), with a record of the
// thread's registers: the thread goes on with the registers that the
// record has when the handler ends. There are two.
const (
	sigFault     = 1 // the thread's code read or wrote the address, which it cannot
	sigInterrupt = 2 // another thread's hostInterrupt (preemptM)
)

// sigContext is the engine's record.
type sigContext struct {
	x    [31]uint64 // (x[29] is the frame pointer, x[30] the link register)
	sp   uint64
	pc   uint64
	kind uint64
	addr uint64
	nzcv uint64 // the flags
	v    [32][2]uint64
}

// sigEntry is what the engine calls: it calls sigHandler.
func sigEntry()

// sigHandler is called on the gsignal stack, with the g of the code that
// the signal is of.
//
//go:nosplit
//go:nowritebarrierrec
func sigHandler(c *sigContext) {
	gp := getg()
	setg(gp.m.gsignal)
	sigHandle(c, gp)
	setg(gp)
}

//go:nowritebarrierrec
func sigHandle(c *sigContext, gp *g) {
	mp := getg().m
	switch c.kind {
	case sigInterrupt:
		if debug.asyncpreemptoff == 0 && wantAsyncPreempt(gp) {
			if ok, newpc := isAsyncSafePoint(gp, uintptr(c.pc), uintptr(c.sp), uintptr(c.x[30])); ok {
				// Adjust the PC and inject a call to asyncPreempt.
				c.pushCall(abi.FuncPCABI0(asyncPreempt), newpc)
			}
		}
		// Acknowledge the preemption.
		mp.preemptGen.Add(1)
	case sigFault:
		if gp.throwsplit || mp.throwing >= throwTypeRuntime {
			// The code cannot have a panic, or is already dying.
			print("fatal error: unexpected fault at address ", hex(c.addr), ", pc ", hex(c.pc), "\n")
			exit(2)
		}
		// The code panics, as if it called sigpanic where it is.
		gp.sig = _SIGSEGV
		gp.sigcode0 = 0
		gp.sigcode1 = uintptr(c.addr)
		gp.sigpc = uintptr(c.pc)
		// Always save LR to stack so that panics in leaf
		// functions are correctly handled. This smashes
		// the stack frame but we're not going back there
		// anyway.
		sp := c.sp - 16 // needs only sizeof uint64, but must align the stack
		c.sp = sp
		*(*uint64)(unsafe.Pointer(uintptr(sp))) = c.x[30]
		// Make sure a valid frame pointer is saved on the stack so that the
		// frame pointer checks in adjustframe are happy, if they're enabled.
		*(*uint64)(unsafe.Pointer(uintptr(sp - goarch.PtrSize))) = c.x[29]
		if shouldPushSigpanic(gp, gp.sigpc, uintptr(c.x[30])) {
			c.x[30] = uint64(gp.sigpc)
		}
		c.pc = uint64(abi.FuncPCABIInternal(sigpanic))
	}
}

func (c *sigContext) pushCall(targetPC, resumePC uintptr) {
	// Push the LR to stack, as we'll clobber it in order to
	// push the call. The function being pushed is responsible
	// for restoring the LR and setting the SP back.
	// This extra space is known to gentraceback.
	sp := c.sp - 16 // SP needs 16-byte alignment
	c.sp = sp
	*(*uint64)(unsafe.Pointer(uintptr(sp))) = c.x[30]
	// Make sure a valid frame pointer is saved on the stack so that the
	// frame pointer checks in adjustframe are happy, if they're enabled.
	// This is not actually used for unwinding.
	*(*uint64)(unsafe.Pointer(uintptr(sp - goarch.PtrSize))) = c.x[29]
	// Set up PC and LR to pretend the function being signaled
	// calls targetPC at resumePC.
	c.x[30] = uint64(resumePC)
	c.pc = uint64(targetPC)
}

const preemptMSupported = true

// preemptM sends a preemption request to mp. This request may be
// handled asynchronously and may be coalesced with other requests to
// the M. When the request is received, if the running G or P are
// marked for preemption and the goroutine is at an asynchronous
// safe-point, it will preempt the goroutine. It always atomically
// increments mp.preemptGen after handling a preemption request.
func preemptM(mp *m) {
	if mp.procid == 0 {
		mp.preemptGen.Add(1)
		return
	}
	var at [2]uintptr
	switch hostInterrupt(uintptr(mp.procid), (*[2]uintptr)(noescape(unsafe.Pointer(&at)))) {
	case 0:
		// The thread is not in the program's code (or is not yet
		// one): there is nothing to preempt, and this is the request's end.
		mp.preemptGen.Add(1)
	case 2:
		// The thread is in a function of the engine's, and its goroutine
		// is counted as running Go: it is in a system call from now,
		// where whoever stops goroutines finds it.
		godotClaim(mp, at[0], at[1])
		hostClaimed(uintptr(mp.procid))
		mp.preemptGen.Add(1)
	}
}

// sigpanic is where a fault of the program's code goes on (sigHandle).
func sigpanic() {
	gp := getg()
	if !canpanic() {
		throw("unexpected signal during runtime execution")
	}
	if gp.sigcode1 < 0x1000 {
		panicmem()
	}
	if gp.paniconfault {
		panicmemAddr(gp.sigcode1)
	}
	print("unexpected fault address ", hex(gp.sigcode1), "\n")
	throw("fault")
}
