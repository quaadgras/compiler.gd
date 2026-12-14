// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot && !thasm

package runtime

import (
	"internal/abi"
	"internal/runtime/atomic"
	"unsafe"
)

// A GOOS=godot program of a machine's own instructions (GOARCH=amd64 or
// arm64) is an object that is linked with the engine (-buildmode=clang,
// -buildmode=msvc): what it has of a system is the engine's C functions
// below, which are those that a GOARCH=thasm program calls by their
// numbers (os_godot.go), by their names. misc/godot/gohost.h declares
// them.
//
// The engine starts the program by calling go_main (rt0_godot_*.s), which
// does not return, on the thread that the program's main is to run on.
// A function is called on the thread's own stack (the system stack).

//go:cgo_export_static go_main
//go:cgo_export_static go_callback

//go:cgo_import_static gohost_exit
//go:cgo_import_static gohost_write
//go:cgo_import_static gohost_alloc
//go:cgo_import_static gohost_nanotime
//go:cgo_import_static gohost_walltime
//go:cgo_import_static gohost_thread
//go:cgo_import_static gohost_wait
//go:cgo_import_static gohost_wake
//go:cgo_import_static gohost_yield
//go:cgo_import_static gohost_sleep
//go:cgo_import_static gohost_random
//go:cgo_import_static gohost_cpus
//go:cgo_import_static gohost_pagesize

// The addresses of the engine's functions (sys_godot_*.s).
func gohost_exit_addr()
func gohost_write_addr()
func gohost_alloc_addr()
func gohost_nanotime_addr()
func gohost_walltime_addr()
func gohost_thread_addr()
func gohost_wait_addr()
func gohost_wake_addr()
func gohost_yield_addr()
func gohost_sleep_addr()
func gohost_random_addr()
func gohost_cpus_addr()
func gohost_pagesize_addr()

// hostArgs is a call of a function of the engine's: its address, its
// arguments and its result, which are words.
type hostArgs struct {
	fn uintptr
	a  [6]uintptr
	r  uintptr
}

// hostCallC calls the function of its argument, as C does (it is what
// asmcgocall calls).
func hostCallC()

// hostcall calls a function of the engine's on the system stack.
//
//go:nosplit
func hostcall(fn uintptr, a1, a2, a3, a4, a5, a6 uintptr) uintptr {
	args := hostArgs{fn: fn, a: [6]uintptr{a1, a2, a3, a4, a5, a6}}
	asmcgocall(unsafe.Pointer(abi.FuncPCABI0(hostCallC)), noescape(unsafe.Pointer(&args)))
	return args.r
}

//go:nosplit
func hostExit(code uintptr) {
	hostcall(abi.FuncPCABI0(gohost_exit_addr), code, 0, 0, 0, 0, 0)
}

//go:nosplit
func hostWrite(fd uintptr, p unsafe.Pointer, n uintptr) uintptr {
	return hostcall(abi.FuncPCABI0(gohost_write_addr), fd, uintptr(p), n, 0, 0, 0)
}

// hostAlloc returns n bytes of the engine's memory (a multiple of the
// page size, at one), which are zero, or nil.
//
//go:nosplit
func hostAlloc(n uintptr) unsafe.Pointer {
	return unsafe.Pointer(hostcall(abi.FuncPCABI0(gohost_alloc_addr), n, 0, 0, 0, 0, 0))
}

//go:nosplit
func hostNanotime() int64 {
	return int64(hostcall(abi.FuncPCABI0(gohost_nanotime_addr), 0, 0, 0, 0, 0, 0))
}

//go:nosplit
func hostWalltime() int64 {
	return int64(hostcall(abi.FuncPCABI0(gohost_walltime_addr), 0, 0, 0, 0, 0, 0))
}

//go:nosplit
func hostWait(addr unsafe.Pointer, value uintptr, ns int64) {
	hostcall(abi.FuncPCABI0(gohost_wait_addr), uintptr(addr), value, uintptr(ns), 0, 0, 0)
}

//go:nosplit
func hostWake(addr unsafe.Pointer, n uintptr) {
	hostcall(abi.FuncPCABI0(gohost_wake_addr), uintptr(addr), n, 0, 0, 0, 0)
}

//go:nosplit
func hostYield() {
	// (The function itself is what is called, as C calls it: it is
	// called where there is little stack, and has no arguments.)
	asmcgocall(unsafe.Pointer(abi.FuncPCABI0(gohost_yield_addr)), nil)
}

//go:nosplit
func hostSleep(ns int64) {
	// (As hostYield: its one argument is asmcgocall's.)
	asmcgocall(unsafe.Pointer(abi.FuncPCABI0(gohost_sleep_addr)), unsafe.Pointer(uintptr(ns)))
}

//go:nosplit
func hostRandom(p unsafe.Pointer, n uintptr) {
	hostcall(abi.FuncPCABI0(gohost_random_addr), uintptr(p), n, 0, 0, 0, 0)
}

// threadStart is what the engine calls on a thread of newosproc, with
// its m.
func threadStart()

type mOS struct {
	waitsema uint32 // semaphore for parking on locks

	// stackTop is the end of the thread's stack (newosproc), where
	// threadStart has the thread run.
	stackTop uintptr
	// gdcall is the thread's call of a function of the engine's
	// (godotcall).
	gdcall *gdCall
}

type sigset struct{}

type gsignalStack struct{}

func osinit() {
	numCPUStartup = getCPUCount()
	physPageSize = hostcall(abi.FuncPCABI0(gohost_pagesize_addr), 0, 0, 0, 0, 0, 0)
	memInit()
}

func getCPUCount() int32 {
	if n := int32(hostcall(abi.FuncPCABI0(gohost_cpus_addr), 0, 0, 0, 0, 0, 0)); n > 0 {
		return n
	}
	return 1
}

func goenvs() {
	goenvs_unix()
}

//go:nosplit
func readRandom(r []byte) int {
	hostRandom(unsafe.Pointer(&r[0]), uintptr(len(r)))
	return len(r)
}

// threadStack is the size of the stack of a thread of the program's,
// which the engine's functions run on too. It is the program's memory, not
// the stack that the engine starts the thread with (threadStart leaves
// that one, of a size that the engine's threads have and nothing can ask
// for), and is the stack of a later thread once the thread has ended.
const threadStack = 1 << 20

// threadStackHeader is at the start of a thread's stack, which is the
// end of it that the thread does not reach (the stack grows down, from
// the other end, and the runtime's stack is less than all of it).
type threadStackHeader struct {
	free uintptr // set by threadStart once the thread has left the stack
	next uintptr // of every stack there is, which stays one
}

// threadStacks is every stack that newosproc has made (a
// *threadStackHeader, of memory that is not the heap's).
var threadStacks atomic.Uintptr

// May run with m.p==nil, so write barriers are not allowed.
//
//go:nowritebarrier
func newosproc(mp *m) {
	if godotMSVC {
		// The thread runs on the stack that it has, which the system
		// knows the ends of (it is a megabyte unless the engine's
		// build says otherwise: what the runtime uses of it is less).
		mp.g0.stack.hi = 256 << 10
		if hostcall(abi.FuncPCABI0(gohost_thread_addr), abi.FuncPCABI0(threadStart), uintptr(unsafe.Pointer(mp)), 0, 0, 0, 0) != 0 {
			print("runtime: failed to create new OS thread (have ", mcount(), " already)\n")
			throw("newosproc")
		}
		return
	}
	var stack *threadStackHeader
	for at := threadStacks.Load(); at != 0; {
		s := (*threadStackHeader)(unsafe.Pointer(at))
		if atomic.Loaduintptr(&s.free) != 0 && atomic.Casuintptr(&s.free, 1, 0) {
			stack = s
			break
		}
		at = s.next
	}
	if stack == nil {
		stack = (*threadStackHeader)(sysAllocOS(threadStack+physPageSize, ""))
		if stack == nil {
			throw("runtime: out of memory for a thread's stack")
		}
		for {
			head := threadStacks.Load()
			stack.next = head
			if threadStacks.CompareAndSwap(head, uintptr(unsafe.Pointer(stack))) {
				break
			}
		}
	}
	mp.stackTop = uintptr(unsafe.Pointer(stack)) + threadStack + physPageSize
	// (For threadStart, which says that the stack is free as it leaves it.)
	*(*uintptr)(unsafe.Pointer(mp.stackTop - 8)) = uintptr(unsafe.Pointer(stack))
	// (The size, for mstart, which finds where the stack is.)
	mp.g0.stack.hi = threadStack
	if hostcall(abi.FuncPCABI0(gohost_thread_addr), abi.FuncPCABI0(threadStart), uintptr(unsafe.Pointer(mp)), 0, 0, 0, 0) != 0 {
		print("runtime: failed to create new OS thread (have ", mcount(), " already)\n")
		throw("newosproc")
	}
}

func exitThread(wait *atomic.Uint32) {
	// (A thread ends by returning from threadStart: mstart.)
	throw("exitThread")
}

// Called to initialize a new m (including the bootstrap m).
// Called on the parent thread (main thread in case of bootstrap), can allocate memory.
func mpreinit(mp *m) {
	mp.gdcall = new(gdCall)
}

// Called to initialize a new m (including the bootstrap m).
// Called on the new thread, cannot allocate memory.
func minit() {}

// Called from dropm to undo the effect of an minit.
func unminit() {}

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

// There are no signals: a goroutine is stopped where it asks whether it
// is to be, and a fault of the program's code is the engine's to report.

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

const preemptMSupported = false

func preemptM(mp *m) {}

// sigpanic is what the code calls where a pointer that it is to read or
// write by is nil (the compiler has the check in the code: its
// ssa.ExplicitNilChecks), as the handler of a signal has a failed load go
// on at it elsewhere.
func sigpanic() {
	gp := getg()
	if !canpanic() {
		throw("unexpected nil pointer during runtime execution")
	}
	gp.sig = _SIGSEGV
	panicmem()
}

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

// The engine's own functions are called by their names (//gd:unsafe),
// not by numbers.

//go:linkname syscall_Syscall6 syscall.Syscall6
//go:nosplit
func syscall_Syscall6(trap, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2, err uintptr) {
	return ^uintptr(0), 0, 0
}

//go:linkname syscall_RawSyscall6 syscall.RawSyscall6
//go:nosplit
func syscall_RawSyscall6(trap, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2, err uintptr) {
	return ^uintptr(0), 0, 0
}

// godotCallbacks is the syscall package's function that calls a function
// of its NewCallback, by its number.
var godotCallbacks func(n uintptr, frame unsafe.Pointer)

//go:linkname syscall_setCallbacks syscall.setCallbacks
func syscall_setCallbacks(fn func(n uintptr, frame unsafe.Pointer)) {
	godotCallbacks = fn
}

// The engine calls a function of the program's that syscall.NewCallback
// or syscall.NewCallbackWords gave it with go_callback (sys_godot_*.s),
// on any thread, as C calls Go with cgo: godotCallback is the function of
// every such call, and p is to the number and the argument.
func godotCallback(p unsafe.Pointer) {
	call := (*[2]uintptr)(p)
	if call[0] >= 4096 {
		// (A func of six words to a word: syscall.NewCallbackWords.)
		w := (*[6]uintptr)(unsafe.Pointer(call[1]))
		fn := *(*func(a, b, c, d, e, f uintptr) uintptr)(unsafe.Pointer(&call[0]))
		w[0] = fn(w[0], w[1], w[2], w[3], w[4], w[5])
	} else {
		godotCallbacks(call[0], unsafe.Pointer(call[1]))
	}
}

// gdCall is a call of a function of the engine's, as godotCallC makes it:
// the words of integers and pointers (the ones after those that C has in
// registers are on the stack) and the floating-point numbers, and what the
// function returned in C's registers of each.
type gdCall struct {
	fn     uintptr
	ints   [16]uintptr
	floats [8]uint64
	nints  uintptr
	r      [2]uintptr
	rf     [4]uint64
}

// godotCallC calls the function of its argument, a gdCall, as C does (it
// is what asmcgocall calls).
func godotCallC()

// The kinds of a word of a call of the engine's (as the compiler has them:
// cmd/compile/internal/ssagen's gdunsafe_native.go).
const (
	gdU8 = 1 + iota
	gdU16
	gdU32
	gdWord
	gdI8
	gdI16
	gdI32
	gdF32
	gdF64
)

// godotcall is the code of a //gd:unsafe function: fn is the engine's
// function, frame is where the function's arguments and results are, and
// desc is what they are (how many words of arguments, each as its kind
// and where it is in the frame, kind | offset<<8, and the same of the
// results). The function is called on the thread's stack, as a function
// of C's is by cgo: the goroutine is not running Go from before the call
// to after it, and the engine may call the program in it.
//
//go:nosplit
func godotcall(desc *uint32, fn uintptr, frame unsafe.Pointer) {
	mp := getg().m
	c := mp.gdcall
	c.fn = fn
	n := uintptr(*desc)
	d := (*[64]uint32)(unsafe.Pointer(desc))
	ints, floats := uintptr(0), uintptr(0)
	// (Microsoft's convention has a result of more than eight bytes in
	// memory that the caller has for it, which is the first argument:
	// the call's own, which a call of the program in this one that
	// calls the engine has too, so the function is to have made the
	// result after what it calls.)
	hidden := false
	if godotMSVC {
		rd := (*[64]uint32)(unsafe.Pointer(add(unsafe.Pointer(desc), (n+1)*4)))
		size := uintptr(0)
		for i := uintptr(1); i <= uintptr(rd[0]); i++ {
			if rd[i]&0xff == gdF32 {
				size += 4
			} else {
				size += 8
			}
		}
		if hidden = size > 8; hidden {
			// (After the word that godotCallC keeps the number that
			// the function returns in.)
			c.ints[0] = uintptr(unsafe.Pointer(&c.rf[1]))
			ints = 1
		}
	}
	for i := uintptr(1); i <= n; i++ {
		p := add(frame, uintptr(d[i]>>8))
		var v uintptr
		switch d[i] & 0xff {
		case gdU8:
			v = uintptr(*(*uint8)(p))
		case gdU16:
			v = uintptr(*(*uint16)(p))
		case gdU32:
			v = uintptr(*(*uint32)(p))
		case gdWord:
			v = *(*uintptr)(p)
		case gdI8:
			v = uintptr(*(*int8)(p))
		case gdI16:
			v = uintptr(*(*int16)(p))
		case gdI32:
			v = uintptr(*(*int32)(p))
		case gdF32:
			if godotMSVC {
				v = uintptr(*(*uint32)(p))
				break
			}
			c.floats[floats] = uint64(*(*uint32)(p))
			floats++
			continue
		case gdF64:
			if godotMSVC {
				v = uintptr(*(*uint64)(p))
				break
			}
			c.floats[floats] = *(*uint64)(p)
			floats++
			continue
		}
		if godotMSVC {
			// (An argument is in the register of its kind for where it
			// is among the first four, or on the stack: the word is
			// both, and what godotCallC has in each.)
			if ints >= uintptr(len(c.ints)) {
				throw("gd:unsafe: more arguments than a call of the engine's has")
			}
			if ints < 4 {
				c.floats[ints] = uint64(v)
			}
		}
		c.ints[ints] = v
		ints++
	}
	c.nints = ints

	var r [2]uintptr
	var rf [4]uint64
	if fastcbM != 0 && fastcbM.ptr() == mp && mp.ncgo > 0 {
		// The thread that the engine's calls of the program are resident
		// on (cgocall.go: fastcbM), in one of them (the call below this
		// one that the thread is in, which is its main's, is counted):
		// the goroutine stays as it is, running, while the engine has
		// the call, as fastcbCallC has it, and what the engine calls
		// meanwhile finds it so. (Not for a call that the program's main
		// makes, which it may wait in for as long as the engine runs:
		// that one leaves the scheduler.)
		fastcbCallCDepth++
		fastcbExtEnter(mp)
		asmcgocall(unsafe.Pointer(abi.FuncPCABI0(godotCallC)), unsafe.Pointer(c))
		fastcbExtExit(mp)
		fastcbCallCDepth--
		r, rf = c.r, c.rf
	} else {
		// (As cgocall has it.)
		mp.ncgocall++
		// (Where the thread's own stack is: a call of the program in
		// this one, from a stack that is another, has it be that one,
		// and a resident one leaves it so.)
		g0 := mp.g0
		stk := g0.stack
		entersyscall()
		mp.incgo = true
		mp.ncgo++
		asmcgocall(unsafe.Pointer(abi.FuncPCABI0(godotCallC)), unsafe.Pointer(c))
		// (Before exitsyscall, which may go on with another m.)
		r, rf = c.r, c.rf
		mp.incgo = false
		mp.ncgo--
		if g0.stack != stk {
			g0.stack = stk
			g0.stackguard0 = stk.lo + stackGuard
			g0.stackguard1 = g0.stackguard0
		}
		if fastcbM != 0 && fastcbM.ptr() == mp && readgstatus(getg())&^_Gscan == _Grunning {
			// A call of the program in this one left the goroutine
			// resident (cgocallbackg), which the engine's return finds
			// it as: it is running already, and what was kept to have it
			// wait in this call again is void.
			fastcbSavedPC = 0
		} else {
			exitsyscall()
		}
	}

	// (The frame may be elsewhere than it was: the stack is moved if it
	// grows in a call of the program by the engine.)
	d = (*[64]uint32)(unsafe.Pointer(add(unsafe.Pointer(desc), (n+1)*4)))
	n = uintptr(d[0])
	if n == 0 {
		return
	}
	if godotMSVC && n > 1 {
		// (The words or the numbers of a struct, as they are in memory:
		// in the register for integers if they are eight bytes, or
		// where the function was told.)
		from := unsafe.Pointer(&r[0])
		if hidden {
			from = unsafe.Pointer(&rf[1])
		}
		for i := uintptr(1); i <= n; i++ {
			to := add(frame, uintptr(d[i]>>8))
			if d[i]&0xff == gdF32 {
				*(*uint32)(to) = *(*uint32)(from)
				from = add(from, 4)
			} else {
				*(*uint64)(to) = *(*uint64)(from)
				from = add(from, 8)
			}
		}
		return
	}
	p := add(frame, uintptr(d[1]>>8))
	switch d[1] & 0xff {
	case gdU8, gdI8:
		*(*uint8)(p) = uint8(r[0])
	case gdU16, gdI16:
		*(*uint16)(p) = uint16(r[0])
	case gdU32, gdI32:
		*(*uint32)(p) = uint32(r[0])
	case gdWord:
		*(*uintptr)(p) = r[0]
		if n > 1 {
			*(*uintptr)(add(frame, uintptr(d[2]>>8))) = r[1]
		}
	case gdF32:
		// (C has the numbers of a struct of them together, eight bytes
		// to a register.)
		for i := uintptr(0); i < n; i++ {
			if GOARCH == "arm64" {
				// (Each in a register.)
				*(*uint32)(add(p, i*4)) = uint32(rf[i])
			} else {
				*(*uint32)(add(p, i*4)) = uint32(rf[i/2] >> (32 * (i % 2)))
			}
		}
	case gdF64:
		for i := uintptr(0); i < n; i++ {
			*(*uint64)(add(p, i*8)) = rf[i]
		}
	}
}
