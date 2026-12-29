// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && amd64

package runtime

import (
	"internal/abi"
	"internal/runtime/atomic"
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
const (
	cNativeStackShift = 23
	cNativeStackSize  = 1 << cNativeStackShift // 8 MB
)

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
	// If direct is set, FS is written with the processor's own
	// instruction and no signal is blocked: Go's FS is in GS
	// meanwhile, where sigtramp finds it (cFSGSBase).
	direct uintptr
}

// cFSGSBase is whether the processor's instructions that read and
// write FS and GS may be used (AT_HWCAP2's HWCAP2_FSGSBASE: the kernel
// lets a program use them since Linux 5.9). With them a call of a
// library's function makes no system call, where it made four: two to
// change FS and two to block and unblock the signals, 2 µs of each
// call, which an OpenGL program makes thousands of in a frame.
//
// The signals were blocked because Go's handlers find the goroutine by
// FS. Instead the call leaves Go's FS in GS, which nothing on Linux
// uses in a 64-bit program, and sigtramp, finding an FS that is not
// what GS holds, puts Go's back while the handler runs (sys_linux_amd64.s).
// A thread that never called a library has nothing in GS, and a thread
// that native code made has what its libc left there, nothing.
var cFSGSBase bool

// cHWCap2 is given AT_HWCAP2 as the program starts.
func cHWCap2(val uintptr) {
	cFSGSBase = val&2 != 0 // HWCAP2_FSGSBASE
}

// cMInit is called by minit, on a new thread of Go's, with the signals
// still blocked: GS is where sigtramp finds Go's FS on a thread that is
// in a library's function, and nothing until the thread calls one. (It
// began with its maker's, as clone leaves it.)
//
//go:nosplit
func cMInit() {
	if cFSGSBase {
		cSetGS(0)
	}
}

// cSetGS sets GS, with the processor's instruction.
func cSetGS(v uintptr)

// cNativeTramp is the call itself (cnative_amd64.s): asmcgocall calls it
// on the M's system stack with the frame as its argument, as C would.
func cNativeTramp()

// The native stacks are cNativeSlots of cNativeStackSize bytes each, in
// one range of addresses that is reserved the first time (cNativeRegion):
// what native code calls back into Go on (cNativeCallbackEntry) is told
// by its stack pointer alone which stack it is on, and so what the call
// that it is in changed FS to, before it can look at anything of Go's.
// At the top of each is the record of the calls of native code that the
// M is in: the innermost (cNativeTop.cur) and their frames, copied out
// of the goroutine's stack, which a callback may move.
const (
	cNativeSlots    = 4096
	cNativeMaxDepth = 32
)

// cNativeTop is what is at the top of a native stack.
type cNativeTop struct {
	frames [cNativeMaxDepth]cNativeFrame // the calls, the outermost last
	_      uintptr
	cur    uintptr // the innermost call (*cNativeFrame), or 0
}

// The range of the native stacks, which cNativeCallbackEntry looks at.
var cNativeRegionLo, cNativeRegionSize uintptr

var cNativeRegion struct {
	next  uint32
	lock  mutex
	nfree uint32
	free  [cNativeSlots]uint32 // the slots of Ms that exited
}

// cNativeMExit gives back the native stack of mp, which exits. (Its
// libc's thread pointer is not given to another: what native code keeps
// in its thread's variables is the thread's that exited.)
//
//go:nowritebarrierrec
func cNativeMExit(mp *m) {
	top := mp.cNativeStack
	if top == 0 {
		return
	}
	mp.cNativeStack = 0
	lock(&cNativeRegion.lock)
	cNativeRegion.free[cNativeRegion.nfree] = uint32((top - cNativeRegionLo - 1) / cNativeStackSize)
	cNativeRegion.nfree++
	unlock(&cNativeRegion.lock)
}

// cNativeTopOf returns the record of the native stack whose top is top.
func cNativeTopOf(top uintptr) *cNativeTop {
	return (*cNativeTop)(unsafe.Pointer(top - unsafe.Sizeof(cNativeTop{})))
}

// cNativeStackBounds reports the bounds of mp's native stack, if sp is
// on it: those of its g0 while native code that calls back runs there
// (callbackUpdateSystemStack).
func cNativeStackBounds(mp *m, sp uintptr) (lo, hi uintptr, ok bool) {
	top := mp.cNativeStack
	if top == 0 || sp > top || sp <= top-cNativeStackSize {
		return 0, 0, false
	}
	return top - cNativeStackSize + physPageSize, top - unsafe.Sizeof(cNativeTop{}), true
}

// c23NativeCall makes the call f describes.
//
//go:linkname c23NativeCall
func c23NativeCall(f *cNativeFrame) {
	// What is the M's is looked at with the goroutine kept on it: a
	// goroutine that moved to another M meanwhile would run the call
	// with the other's stack and thread pointers. releasem lets it be
	// preempted again, at entersyscall at the soonest, which is nosplit
	// and keeps it on the M until the call returns. (The runtime's
	// functions are not preempted asynchronously.)
	if f.foreign != 0 && iscgo {
		// A library of the program's own libc's dlopen
		// (cdl_system.go): its thread pointer is the M's.
		f.foreign = 0
	}
	if getg().lockedm == 0 {
		// Native code keeps what is the thread's in its thread's
		// variables (a GL context that is current, EGL's surface,
		// errno): the goroutine that calls it is a thread of C's,
		// one thread from the first call on, until it exits (and the
		// thread with it, as LockOSThread's).
		LockOSThread()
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
				cdlOwnTLS(mp, tls)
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
	// The frame that the call is made with is the native stack's: a
	// callback may move the goroutine's stack, which f may be on.
	top := cNativeTopOf(mp.cNativeStack)
	outer := top.cur
	var nf *cNativeFrame
	if outer == 0 {
		nf = &top.frames[cNativeMaxDepth-1]
		// The native stack is below its record.
		f.stacktop = uintptr(unsafe.Pointer(top)) &^ 15
	} else {
		// A call of native code that called back: on, below.
		if outer == uintptr(unsafe.Pointer(&top.frames[0])) {
			throw("runtime: native code calls back too deep")
		}
		nf = (*cNativeFrame)(unsafe.Pointer(outer - unsafe.Sizeof(cNativeFrame{})))
		f.stacktop = 0
	}
	if f.foreign != 0 {
		f.tls = mp.cForeignTLS
		if f.fixedTLS != 0 {
			f.tls = f.fixedTLS
		}
		f.gofs = cdlGoFS(mp)
		f.sigblock = cdlBlocked
		f.direct = 0
		if cFSGSBase && f.gofs != 0 && debug.cnativesyscall == 0 {
			f.direct = 1
		}
	}
	memmove(unsafe.Pointer(nf), unsafe.Pointer(f), unsafe.Sizeof(*f))
	top.cur = uintptr(unsafe.Pointer(nf))
	releasem(mp)
	entersyscall()
	osPreemptExtEnter(mp)
	// As cgocall: what a callback finds (cgocallbackg).
	mp.incgo = true
	mp.ncgo++
	asmcgocall(unsafe.Pointer(abi.FuncPCABI0(cNativeTramp)), unsafe.Pointer(nf))
	// Still the M's, which the goroutine may leave at exitsyscall.
	mp.incgo = false
	mp.ncgo--
	top.cur = outer
	f.r0, f.r1, f.f0, f.f1 = nf.r0, nf.r1, nf.f0, nf.f1
	osPreemptExtExit(mp)
	exitsyscall()
}

// cNativeStackAlloc returns the top of a new native stack, below which
// a page faults.
func cNativeStackAlloc() uintptr {
	lock(&cNativeRegion.lock)
	defer unlock(&cNativeRegion.lock)
	if cNativeRegionLo == 0 {
		// At a multiple of the size, which the entry's arithmetic
		// does not need, but a look at an address in a debugger does.
		n := uintptr(cNativeSlots) * cNativeStackSize
		p, err := mmap(nil, n+cNativeStackSize, _PROT_NONE, _MAP_ANON|_MAP_PRIVATE|0x4000 /* MAP_NORESERVE */, -1, 0)
		if err != 0 {
			throw("runtime: cannot reserve the stacks for native code")
		}
		cNativeRegionSize = n
		cNativeRegionLo = alignUp(uintptr(p), cNativeStackSize)
	}
	if n := cNativeRegion.nfree; n > 0 {
		cNativeRegion.nfree--
		slot := cNativeRegion.free[n-1]
		top := cNativeRegionLo + uintptr(slot+1)*cNativeStackSize
		*cNativeTopOf(top) = cNativeTop{}
		return top
	}
	if cNativeRegion.next == cNativeSlots {
		throw("runtime: too many threads call native code")
	}
	lo := cNativeRegionLo + uintptr(cNativeRegion.next)*cNativeStackSize
	cNativeRegion.next++
	if _, e := mprotect(unsafe.Pointer(lo+physPageSize), cNativeStackSize-physPageSize, _PROT_READ|_PROT_WRITE); e != 0 {
		throw("runtime: cannot allocate a stack for native code")
	}
	return lo + cNativeStackSize
}

// Callbacks: native code that calls a function of the program's, given
// a pointer to it, calls an entry point that c23NewCallback made, a few
// instructions of machine code (made at run time, since there is no C
// compiler to make them before) that load the callback's number and
// jump to cNativeCallbackEntry (cnative_amd64.s). That puts back what
// Go's code wants (FS, if the call that it is in changed it, and the
// signals that were not blocked) and calls cgocallback as cgo's
// crosscall2 does: the goroutine that made the call that the callback is
// in runs it, on its own stack, as if it came back from a system call
// (cgocallbackg), and the native code goes on when it returns.
//
// Native code calls back on the thread of the call that it is in, which
// cNativeCallbackEntry knows by the stack pointer, on that call's native
// stack, or on a thread that it made (an audio thread, a library's
// worker). That has no M: cgocallback gives it one of the extra Ms for
// the callback (needm), as it does C's threads with cgo's, and takes it
// back after (dropm). Without cgo's, there are extra Ms once a callback
// is made (as on Windows without cgo), and the thread's FS is its libc's
// (the borrowed loader's, cdl.go), in which Go's g is not: the entry
// points FS at a word of its frame, which needm puts the M's g0 in, and
// puts the libc's back after. While the callback runs it is the thread of
// its M as any other is: Go's FS is the M's tls, where a call of native
// code puts it back from (cdlGoFS), and the thread pointer that the M calls
// native code with is the thread's own (cNativeThreadEnter). The thread's
// signals are as native code left them: blocked, if it was made in a call
// (cNativeTramp blocks them), which the M keeps (minitSignalMask).

// cNativeCallbackFrame is what cNativeCallbackEntry gives the callback:
// the arguments as the convention passes them, and the results.
type cNativeCallbackFrame struct {
	ints   [6]uintptr    // RDI, RSI, RDX, RCX, R8, R9
	floats [8]uint64     // XMM0-XMM7
	stackp uintptr       // the first of the arguments of the stack
	ctxt   uintptr       // the callback's number
	r0, r1 uintptr       // RAX, RDX
	f0, f1 uint64        // XMM0, XMM1
	call   *cNativeFrame // the call of native code that this is in, or nil

	// A thread that native code made, in a program without cgo's: its
	// libc's thread pointer, put back after, and the word that Go's
	// FS points after (where Go keeps g, which needm sets) meanwhile.
	foreignFS uintptr
	gslot     uintptr
	foreignGS uintptr // what the thread had in GS, put back after (cFSGSBase)
}

// cNativeCallbackEntry is what the entry points jump to (cnative_amd64.s).
func cNativeCallbackEntry()

// The entry points are in one range of addresses that is reserved the
// first time: cNativeStubSize bytes each, made a batch at a time, the
// callback's number being where it is. The range is the runtime's
// (rtMemAdd): C can call through a pointer to an entry point, not look
// at its bytes or count from it to another.
const (
	cNativeMaxCallbacks = 1 << 21
	cNativeStubSize     = 32
	cNativeStubBatch    = 64 << 10 / cNativeStubSize
)

var cNativeCallbacks struct {
	lock    mutex
	base    uintptr
	n, made uint32
	handler func(frame unsafe.Pointer) // what each is a call of
}

// c23CallbackRegion returns the range of the entry points, reserving it
// the first time.
//
//go:linkname c23CallbackRegion
func c23CallbackRegion() (base, size uintptr) {
	cb := &cNativeCallbacks
	lock(&cb.lock)
	defer unlock(&cb.lock)
	cNativeCallbackReserve()
	return cb.base, cNativeMaxCallbacks * cNativeStubSize
}

func cNativeCallbackReserve() {
	cb := &cNativeCallbacks
	if cb.base != 0 {
		return
	}
	n := uintptr(cNativeMaxCallbacks * cNativeStubSize)
	p, err := mmap(nil, n, _PROT_NONE, _MAP_ANON|_MAP_PRIVATE|0x4000 /* MAP_NORESERVE */, -1, 0)
	if err != 0 {
		throw("runtime: cannot reserve entry points for native code")
	}
	rtMemAdd(p, n)
	cb.base = uintptr(p)
}

// c23SetCallbackHandler says what native code that calls an entry point
// calls: handler, given the cNativeCallbackFrame, whose ctxt is the
// entry point's number.
//
//go:linkname c23SetCallbackHandler
func c23SetCallbackHandler(handler func(frame unsafe.Pointer)) {
	lock(&cNativeCallbacks.lock)
	cNativeCallbacks.handler = handler
	unlock(&cNativeCallbacks.lock)
}

// c23NewCallback returns the number and the address of a new entry
// point, which is kept until the program exits: native code may call it
// any time after.
//
//go:linkname c23NewCallback
func c23NewCallback() (id uint32, addr uintptr) {
	cNativeExtraM()
	cb := &cNativeCallbacks
	lock(&cb.lock)
	defer unlock(&cb.lock)
	cNativeCallbackReserve()
	id = cb.n
	if id == cNativeMaxCallbacks {
		throw("runtime: too many functions of the program's for native code to call")
	}
	if id == cb.made {
		// A batch of entry points, each of which loads its number
		// into R11 and jumps to cNativeCallbackEntry:
		//	movabs $n, %r11; movabs $entry, %r10; jmp *%r10
		p := unsafe.Pointer(cb.base + uintptr(id)*cNativeStubSize)
		const size = cNativeStubBatch * cNativeStubSize
		if _, e := mprotect(p, size, _PROT_READ|_PROT_WRITE); e != 0 {
			throw("runtime: cannot map entry points for native code")
		}
		entry := uint64(abi.FuncPCABI0(cNativeCallbackEntry))
		for i := uintptr(0); i < cNativeStubBatch; i++ {
			code := (*[cNativeStubSize]byte)(unsafe.Add(p, i*cNativeStubSize))
			for j := range code {
				code[j] = 0xcc // int3
			}
			n := uint64(id) + uint64(i)
			code[0], code[1] = 0x49, 0xbb
			for j := 0; j < 8; j++ {
				code[2+j] = byte(n >> (8 * j))
			}
			code[10], code[11] = 0x49, 0xba
			for j := 0; j < 8; j++ {
				code[12+j] = byte(entry >> (8 * j))
			}
			code[20], code[21], code[22] = 0x41, 0xff, 0xe2
		}
		if _, e := mprotect(p, size, _PROT_READ|_PROT_EXEC); e != 0 {
			throw("runtime: cannot make entry points for native code executable")
		}
		cb.made += cNativeStubBatch
	}
	cb.n++
	return id, cb.base + uintptr(id)*cNativeStubSize
}

// cNativeExtraM makes the first extra M, for a callback on a thread that
// native code made (needm), in a program without cgo's (which has one
// from the start: mstartm0).
func cNativeExtraM() {
	if iscgo || cNativeHasExtraM.Load() {
		return
	}
	lock(&cNativeCallbacks.lock)
	if !cNativeHasExtraM.Load() {
		systemstack(func() {
			cgoHasExtraM = true
			newextram()
		})
		cNativeHasExtraM.Store(true)
	}
	unlock(&cNativeCallbacks.lock)
}

var cNativeHasExtraM atomic.Bool

// cNativeCallbackGo is what cgocallback calls, on the goroutine.
func cNativeCallbackGo(frame unsafe.Pointer) {
	h := cNativeCallbacks.handler
	if h == nil {
		throw("runtime: native code calls an entry point that nothing handles")
	}
	done := false
	defer func() {
		if !done {
			cNativeUnwind((*cNativeCallbackFrame)(frame))
		}
	}()
	f := (*cNativeCallbackFrame)(frame)
	if f.foreignFS == 0 {
		h(frame)
		done = true
		return
	}
	mp := getg().m
	tls := mp.cForeignTLS
	mp.cForeignTLS = f.foreignFS
	cNativeThreadEnter(mp)
	h(frame)
	cNativeThreadExit(f)
	mp.cForeignTLS = tls
	done = true
}

// cNativeThreadEnter makes a thread that native code made, which needm gave
// mp for a callback, the thread of mp to what looks for Go's FS: from the
// word of the callback's frame it is moved to mp's tls, where it is on every
// thread of Go's, and to GS, by which sigtramp finds it if it comes while a
// library's function runs.
//
// Without that a call of native code from the callback put FS back to mp's
// tls, in which there was no g (or an old one): a callback in that call was
// taken for one on a thread with no M, got another M, and left the thread
// with no signal stack and nothing in GS as that M was given back, and the
// next signal ended the program.
//
// The callback's goroutine is locked to the thread (cgocallbackg), so that
// what is the thread's stays right for it if it is stopped and goes on.
//
//go:nosplit
func cNativeThreadEnter(mp *m) {
	mp.tls[0] = uintptr(unsafe.Pointer(getg()))
	fs := cdlGoFS(mp)
	cSetFS(fs)
	if cFSGSBase {
		cSetGS(fs)
	}
}

// cNativeThreadExit undoes cNativeThreadEnter, for dropm, which gives mp to
// other threads while this one still runs: nothing of it may be found by FS
// or GS then. (cNativeCallbackEntry puts the thread's own back.)
//
//go:nosplit
func cNativeThreadExit(f *cNativeCallbackFrame) {
	gp := getg()
	f.gslot = uintptr(unsafe.Pointer(gp))
	cSetFS(uintptr(unsafe.Pointer(&f.gslot)) + 8)
	if cFSGSBase {
		cSetGS(0)
	}
	gp.m.tls[0] = 0
}

// cSetFS sets FS, with the processor's instruction if it may be used and
// with the system call if not. Go's g is found by it from then on.
func cSetFS(v uintptr)

// cNativeUnwind ends the call of native code that a callback that
// panics is in: the panic goes on past it (as past C's frames, with
// cgo's), and the M is in the call outside it, if any, or in none.
// unwindm, the next deferred call, puts g0's stack pointer back, and its
// own stack's bounds with it if that is off the native stack.
func cNativeUnwind(f *cNativeCallbackFrame) {
	mp := getg().m
	if f.call == nil || mp.cNativeStack == 0 {
		return
	}
	top := cNativeTopOf(mp.cNativeStack)
	call := uintptr(unsafe.Pointer(f.call))
	if call == uintptr(unsafe.Pointer(&top.frames[cNativeMaxDepth-1])) {
		top.cur = 0
	} else {
		top.cur = call + unsafe.Sizeof(cNativeFrame{})
	}
}

// c23NativeOwned reports whether p is an address of native memory that
// is mapped (internal/c23's: a pointer to a function of native code's).
//
//go:linkname c23NativeOwned
func c23NativeOwned(p unsafe.Pointer) bool {
	a := uintptr(p)
	if !cNativeOwned(a) {
		return false
	}
	_, ok := cNativeExtent(a)
	return ok
}

// cNativeStub reports whether v is the address of an entry point that
// c23NewCallback made: the beginning of one.
func cNativeStub(v uintptr) bool {
	cb := &cNativeCallbacks
	return cb.base != 0 && v-cb.base < uintptr(cb.n)*cNativeStubSize && (v-cb.base)%cNativeStubSize == 0
}
