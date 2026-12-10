// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build thasm

package runtime

import (
	"internal/abi"
	"internal/runtime/atomic"
	"unsafe"
)

// GOOS=godot is a program that the Godot engine runs: what it has of a
// system is what the engine gives it, in the functions below. They are
// called as C functions are (sys_godot_*.s), so that an engine implements
// them in C.
//
// For GOARCH=thasm a function is called by its number (SVC $n): the
// program is not linked with the engine. The numbers are the engine's
// interface, they do not change.
//
//	16 exit(code)
//	17 write(fd, p, n) n     (1 and 2: the engine's output and errors)
//	18 map(addr, n, access) address, or 0
//	19 unmap(addr, n)
//	20 protect(addr, n, access) 0, or not
//	21 discard(addr, n)       (the memory's contents are not needed)
//	22 nanotime() ns
//	23 walltime() ns         (since 1970)
//	24 thread(pc, sp, arg) 0, or not
//	25 threadexit()
//	26 wait(addr, value, ns) (while the 32 bits at addr are value; ns < 0: for ever)
//	27 wake(addr, n)
//	28 yield()
//	29 sleep(ns)
//	30 random(p, n)
//	31 cpus() n
//	32 pagesize() n
//	33 signals(pc)           (the handler of signals: see signal_godot.go)
//	34 sigstack(top)         (of this thread)
//	35 sigreturn(record)     (the end of a handler: does not return)
//	36 self() id             (of this thread)
//	37 interrupt(id, at) 1 if the thread has the signal, 0 if it cannot (it is not in the program's code), 2 if it is in a //gd:unsafe function, which is the caller's to make a system call (godotClaim): at has the stack pointer and the return address
//	38 callbacks(pc)         (what the engine calls the program by: callbackEntry)
//	39 callbackreturn()      (the end of a call of the engine's: does not return)
//	40 call(n, a1, ..., a6) r1, r2   (the function of number n)
//	41 claims(pc, eager)     (where a //gd:unsafe function that was made a system call returns to, godotClaimed, and where one is called from while eager is on, godotEager)
//	42 claimdone()           (of this thread, there)
//	43 claimed(id)           (the thread of interrupt's 2 is in a system call)
//	44                       (the call of godotEager: the function that the engine kept, as a system call)
//	45 eager(on)             (every call of a //gd:unsafe function is a system call from its start: godotEager)
//
// The functions from 256 are the engine's own, which a program calls with
// the syscall package: syscall.Syscall6(n, ...) is one that may be long, or
// call the program (it is not counted as running Go), syscall.RawSyscall6
// one that is neither.
//
// The engine calls a function of the program's that syscall.NewCallback
// gave it, with a pointer (to the arguments and where the results go), on
// any thread, as C calls Go with cgo.
//
// access is 0 (the addresses are reserved, any use of them is a fault) or
// 3 (memory that is read and written, zero when first used).

func hostExit(code uintptr)

//go:noescape
func hostWrite(fd uintptr, p unsafe.Pointer, n uintptr) uintptr

//go:noescape
func hostMap(addr unsafe.Pointer, n, access uintptr) unsafe.Pointer

//go:noescape
func hostUnmap(addr unsafe.Pointer, n uintptr)

//go:noescape
func hostProtect(addr unsafe.Pointer, n, access uintptr) uintptr

//go:noescape
func hostDiscard(addr unsafe.Pointer, n uintptr)
func hostNanotime() int64
func hostWalltime() int64

//go:noescape
func hostThread(pc, sp uintptr, arg unsafe.Pointer) uintptr

//go:noescape
func hostWait(addr unsafe.Pointer, value uintptr, ns int64)

//go:noescape
func hostWake(addr unsafe.Pointer, n uintptr)
func hostYield()
func hostSleep(ns int64)

//go:noescape
func hostRandom(p unsafe.Pointer, n uintptr)
func hostCPUs() uintptr
func hostPageSize() uintptr
func hostSignals(pc uintptr)
func hostSigstack(top uintptr)
func hostSelf() uintptr
func hostInterrupt(id uintptr, at *[2]uintptr) uintptr
func hostClaims(pc, eager uintptr)
func hostEager(on uintptr)

// godotEager is where a call of a //gd:unsafe function is made from while
// hostEager is on.
func godotEager()
func hostClaimDone()
func hostClaimed(id uintptr)

// godotClaimed is where a call of a //gd:unsafe function that was made a
// system call returns to.
func godotClaimed()
func godotClaimed1()
func hostCallbacks(pc uintptr)
func hostCall(n, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2 uintptr)
func hostCallLong(n, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2 uintptr)

// callbackEntry is what the engine calls the program by.
func callbackEntry()
func callbackFast()

// threadStart is where a thread of hostThread starts: its argument is the m.
func threadStart()

type mOS struct {
	waitsema uint32 // semaphore for parking on locks
}

type sigset struct{}

type gsignalStack struct{}

func osinit() {
	numCPUStartup = getCPUCount()
	physPageSize = hostPageSize()
	hostSignals(abi.FuncPCABI0(sigEntry))
	hostCallbacks(abi.FuncPCABI0(callbackEntry))
	hostClaims(abi.FuncPCABI0(godotClaimed), abi.FuncPCABI0(godotEager))
}

func getCPUCount() int32 {
	if n := int32(hostCPUs()); n > 0 {
		return n
	}
	return 1
}

func goenvs() {
	envs = []string{} // the engine's programs have no environment
}

//go:nosplit
func readRandom(r []byte) int {
	if len(r) > 0 {
		hostRandom(unsafe.Pointer(&r[0]), uintptr(len(r)))
	}
	return len(r)
}

// May run with m.p==nil, so write barriers are not allowed.
//
//go:nowritebarrier
func newosproc(mp *m) {
	stk := unsafe.Pointer(mp.g0.stack.hi)
	if hostThread(abi.FuncPCABI0(threadStart), uintptr(stk), unsafe.Pointer(mp)) != 0 {
		print("runtime: failed to create new OS thread (have ", mcount(), " already)\n")
		throw("newosproc")
	}
}

//go:noescape
func exitThread(wait *atomic.Uint32)

// Called to initialize a new m (including the bootstrap m).
// Called on the parent thread (main thread in case of bootstrap), can allocate memory.
func mpreinit(mp *m) {
	mp.gsignal = malg(32 * 1024)
	mp.gsignal.m = mp
}

// Called to initialize a new m (including the bootstrap m).
// Called on the new thread, cannot allocate memory.
func minit() {
	mp := getg().m
	mp.procid = uint64(hostSelf())
	hostSigstack(mp.gsignal.stack.hi)
}

// Called from dropm to undo the effect of an minit.
func unminit() {
	hostSigstack(0)
	getg().m.procid = 0 // (the thread is no more the m's: preemptM)
}

// Called from mexit, but not from dropm, to undo the effect of thread-owned
// resources in minit, semacreate, or elsewhere. Do not take locks after calling this.
//
// This always runs without a P, so //go:nowritebarrierrec is required.
//
//go:nowritebarrierrec
func mdestroy(mp *m) {}

//go:nosplit
func futexsleep(addr *uint32, val uint32, ns int64) {
	hostWait(unsafe.Pointer(addr), uintptr(val), ns)
}

//go:nosplit
func futexwakeup(addr *uint32, cnt uint32) {
	hostWake(unsafe.Pointer(addr), uintptr(cnt))
}

//go:nosplit
func osyield() { hostYield() }

//go:nosplit
func osyield_no_g() { hostYield() }

//go:nosplit
func usleep(usec uint32) { hostSleep(int64(usec) * 1000) }

//go:nosplit
func usleep_no_g(usec uint32) { hostSleep(int64(usec) * 1000) }

//go:nosplit
func exit(code int32) { hostExit(uintptr(code)) }

//go:nosplit
func write1(fd uintptr, p unsafe.Pointer, n int32) int32 {
	return int32(hostWrite(fd, p, uintptr(n)))
}

func open(name *byte, mode, perm int32) int32        { return -1 }
func closefd(fd int32) int32                         { return -1 }
func read(fd int32, p unsafe.Pointer, n int32) int32 { return -1 }

//go:nosplit
func nanotime1() int64 { return hostNanotime() }

//go:nosplit
func walltime() (sec int64, nsec int32) {
	ns := hostWalltime()
	return ns / 1e9, int32(ns % 1e9)
}

//go:nosplit
func cputicks() int64 { return nanotime() }

// There are no signals as a system has them, to send and to be sent:
// what the engine has of them is in signal_godot.go.

const (
	_NSIG    = 0
	_SIGSEGV = 0xb
)

func signame(sig uint32) string { return "" }

func crash() { hostExit(2) }

func initsig(preinit bool) {}

//go:nosplit
func sigsave(p *sigset) {}

//go:nosplit
func msigrestore(sigmask sigset) {}

//go:nosplit
//go:nowritebarrierrec
func clearSignalHandlers() {}

//go:nosplit
func sigblock(exiting bool) {}

func setProcessCPUProfiler(hz int32) {}
func setThreadCPUProfiler(hz int32)  {}
func sigdisable(uint32)              {}
func sigenable(uint32)               {}
func sigignore(uint32)               {}

//go:nowritebarrierrec
//go:nosplit
func libpreinit() {}

//go:nowritebarrierrec
//go:nosplit
func newosproc0(stacksize uintptr, fn unsafe.Pointer) {
	throw("bad newosproc0")
}

//go:linkname syscall_hostWrite syscall.hostWrite
//go:nosplit
func syscall_hostWrite(fd uintptr, p unsafe.Pointer, n uintptr) uintptr {
	return hostWrite(fd, p, n)
}

//go:linkname sysrand_hostRandom crypto/internal/sysrand.hostRandom
//go:nosplit
func sysrand_hostRandom(p unsafe.Pointer, n uintptr) {
	hostRandom(p, n)
}

//go:linkname os_sigpipe os.sigpipe
func os_sigpipe() {}

//go:linkname syscall_Syscall6 syscall.Syscall6
//go:nosplit
func syscall_Syscall6(trap, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2, err uintptr) {
	// As cgocall has it: the m is in a call of C's, in which C may
	// call Go (cgocallbackg, which leaves it so).
	mp := getg().m
	mp.incgo = true
	mp.ncgo++
	entersyscall()
	r1, r2 = hostCallLong(trap, a1, a2, a3, a4, a5, a6)
	// (Before exitsyscall, which may go on with another m.)
	mp.incgo = false
	mp.ncgo--
	exitsyscall()
	return
}

//go:linkname syscall_RawSyscall6 syscall.RawSyscall6
//go:nosplit
func syscall_RawSyscall6(trap, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2, err uintptr) {
	r1, r2 = hostCall(trap, a1, a2, a3, a4, a5, a6)
	return
}

// godotClaims is that the engine keeps which of its functions a thread is
// in, for a goroutine to be made one that is in a system call there by
// another thread (godotClaim): GOARCH=thasm.
const godotClaims = true

// sigpanicIsCalled is for a program without signals (trace_nogodot.go).
const sigpanicIsCalled = false

// godotCallbacks is the syscall package's function that calls a function
// of its NewCallback, by its number.
var godotCallbacks func(n uintptr, frame unsafe.Pointer)

//go:linkname syscall_setCallbacks syscall.setCallbacks
func syscall_setCallbacks(fn func(n uintptr, frame unsafe.Pointer)) {
	godotCallbacks = fn
}

// godotCallback is the function of every call of the engine's
// (callbackEntry): p is to the number and the argument.
func godotCallback(p unsafe.Pointer) {
	call := (*[2]uintptr)(p)
	if call[0] >= 4096 {
		// (A func of six words to a word: see callbackFast.)
		w := (*[6]uintptr)(unsafe.Pointer(call[1]))
		fn := *(*func(a, b, c, d, e, f uintptr) uintptr)(unsafe.Pointer(&call[0]))
		w[0] = fn(w[0], w[1], w[2], w[3], w[4], w[5])
		return
	}
	godotCallbacks(call[0], unsafe.Pointer(call[1]))
}

// A call of a function of the engine's by its name or its address (a
// //gd:unsafe function) may be long, and the engine may call the program
// in it, as in a call of C's (cgocall), for which a goroutine is not
// running Go from before the call to after it (entersyscall, exitsyscall).
// That is most of what a short call costs, so here the goroutine goes on
// as one that is running Go, and the engine keeps that the thread is in
// such a call. It is made one that is in a system call only when that is
// needed, at the call (the stack pointer and the return address that the
// function has there are what the goroutine is stopped at: the function
// has no frame, and the compiler keeps what its arguments point to alive
// until it returns, see walk's order):
//
//   - by the thread that would stop it (preemptM, which every way of
//     stopping a running goroutine has, finds from the engine that the
//     thread is in such a call: godotClaim);
//   - by itself, when the engine calls the program in the function
//     (callbackEntry: godotEnter).
//
// The engine then has the function's return go on at godotClaimed, where
// the system call ends (godotLeave). A call that nothing needed to stop is
// as one of a function of Go's.
//
// An execution trace has what a goroutine does from its own thread only,
// so while there is one every such call is a system call from its start
// (hostEager, godotEager), as a call of C's is.

// godotClaim makes the goroutine of mp, which is in a //gd:unsafe function
// called with the stack pointer sp and the return address pc (and stays in
// it until hostClaimed), one that is in a system call, as reentersyscall
// does for its own.
//
//go:nowritebarrierrec
func godotClaim(mp *m, sp, pc uintptr) {
	gp := mp.curg
	if gp == nil || mp.p == 0 || readgstatus(gp)&^_Gscan != _Grunning {
		throw("godotClaim: the thread is not running a goroutine")
	}
	pp := mp.p.ptr()
	gp.stackguard0 = stackPreempt
	gp.throwsplit = true
	mp.syscalltick = pp.syscalltick
	mp.oldp.set(pp)
	gp.sched.pc = pc
	gp.sched.sp = sp
	gp.sched.lr = 0
	bp := sp - 8 // (the frame pointer of a function that calls another is under its frame)
	gp.sched.bp = bp
	gp.syscallsp = sp
	gp.syscallpc = pc
	gp.syscallbp = bp
	mp.incgo = true
	mp.ncgo++
	casgstatus(gp, _Grunning, _Gsyscall)
}

// godotEnter is the goroutine's own godotClaim, for a call of the
// program by the engine (callbackEntry).
//
//go:nosplit
func godotEnter(pc, sp uintptr) {
	mp := getg().m
	mp.incgo = true
	mp.ncgo++
	reentersyscall(pc, sp, sp-8)
}

// godotResume is the end of the system call of godotClaim for a call of
// the program by the engine (callbackFast): the goroutine goes on as one
// that is running Go, in the //gd:unsafe function still.
//
//go:nosplit
func godotResume() {
	// (The goroutine may go on by another m's doing, but on this thread:
	// callbackFast unlocks it after the call.)
	lockOSThread()
	mp := getg().m
	mp.incgo = false
	mp.ncgo--
	exitsyscall()
}

// godotCallbackFast is the engine's call of the program on a goroutine
// that is in a //gd:unsafe function (callbackFast): the function of the
// syscall package's is called on the goroutine, which callbackFast has
// stay on its thread.
func godotCallbackFast(n, frame uintptr) {
	godotCallbacks(n, unsafe.Pointer(frame))
}

// godotLeave is the end of the system call of godotClaim or godotEnter
// (godotClaimed).
//
//go:nosplit
func godotLeave() {
	hostClaimDone()
	// (Before exitsyscall, which may go on with another m.)
	mp := getg().m
	mp.incgo = false
	mp.ncgo--
	exitsyscall()
}
