// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && amd64

package runtime

import (
	"internal/abi"
	"internal/runtime/atomic"
	"internal/runtime/syscall/linux"
	"unsafe"
)

// dlopen for a program with no libc of its own (a static program of
// cmd/cc's): graphics.gd's borrowed loader (startup/internal/dlopen),
// in Go.
//
// The first dlopen maps a small helper program (cdl_helper_amd64.go,
// linked against the host's glibc or musl) and the host's dynamic loader
// into the process, and jumps to the loader with an initial stack as the
// kernel would make it. The loader loads libc, which the helper's main
// starts threads with, 63 of them, that park: each has a thread pointer
// of that libc's. main then calls back (cdlCallback) with dlopen, dlsym,
// dlclose and dlerror, the thread pointers and a function that makes
// more, and the callback returns from where the jump was made, the
// helper's stack left behind. A library that dlopen loads is the host's
// libc's to run: each M is given one of the parked threads' thread
// pointers, the first time it calls such a library, and a call of one
// (c23NativeCall with foreign set) runs with it in FS, which Go has its
// own TLS in, and with the asynchronous signals blocked, whose handlers
// find the goroutine by FS.
//
// The pointers that dlsym gives are the functions themselves: every call
// of the program's of a library's function is through c23NativeCall, so
// none needs a trampoline of its own, nor do the pointers that a library
// gives for others (vkGetInstanceProcAddr's).

// cdl is what the helper gave, once it ran.
var cdl struct {
	lock   mutex
	tried  bool
	ok     bool
	errmsg *byte // why it did not run, as a C string

	dlopen, dlsym, dlclose, dlerror uintptr
	pool                            uintptr // the parked threads' thread pointers: [64]uintptr
	tcbCreate                       uintptr // makes another, in the libc's context
	mainTLS                         uintptr // the thread pointer the helper's main had
	next                            atomic.Int32
	tidOff                          uintptr // where a thread's id is from its thread pointer, if it is to be set
	tcbSema                         uint32  // 1 while no new one is being made
	spareLock                       mutex
	spare                           []uintptr
}

// cdlPoolSize is the helper's TLS_POOL_SIZE.
const cdlPoolSize = 64

// cdlBlocked is the signals blocked while a library's libc's thread
// pointer is in FS: all but those that a fault raises, which still end
// the program at once.
const cdlBlocked = ^uint64(1<<(_SIGILL-1) | 1<<(_SIGTRAP-1) | 1<<(_SIGABRT-1) | 1<<(_SIGBUS-1) | 1<<(_SIGFPE-1) | 1<<(_SIGSEGV-1))

// cdlLaunchCtx is what cdlLaunch and cdlCallback share (cdl_amd64.s).
type cdlLaunchCtx struct {
	sp, entry uintptr    // the initial stack and the loader's entry
	gofs      uintptr    // Go's FS, put back by the callback
	saved     [8]uintptr // what cdlLaunch keeps of C's: BX, BP, R12-R15, SP
	ptrs      [6]uintptr // what the helper's main gave
	ftls      uintptr    // its thread pointer
}

var cdlCtx cdlLaunchCtx

func cdlLaunch()
func cdlCallback()

// cdlErr records why dlopen cannot work.
func cdlErr(s string) {
	b := make([]byte, len(s)+1)
	copy(b, s)
	cdl.errmsg = &b[0]
}

// cdlSetup runs the helper, the first time that it is asked for.
func cdlSetup() bool {
	lock(&cdl.lock)
	defer unlock(&cdl.lock)
	if !cdl.tried {
		cdl.tried = true
		cdl.ok = cdlRun()
	}
	return cdl.ok
}

func cdlRun() bool {
	if iscgo {
		// The program's libc's (cdl_system.go). A second libc in the
		// process would upset it: after the helper ran, threads that
		// runtime/cgo started and that ended kept new ones from
		// starting.
		if !cdlSystem() {
			cdlErr("dlopen: the program's libc has no dlopen")
			return false
		}
		return true
	}
	helper := cdlHelperMusl
	switch {
	case cdlHasGlibc():
		helper = cdlHelperGlibc
	case cdlExists("/lib/ld-musl-x86_64.so.1\x00"):
	default:
		cdlErr("dlopen: neither glibc nor musl is installed")
		return false
	}
	fd, _, e := linux.Syscall6(319, uintptr(unsafe.Pointer(&[]byte("gdhelper\x00")[0])), 1 /* MFD_CLOEXEC */, 0, 0, 0, 0)
	if e != 0 {
		cdlErr("dlopen: memfd_create failed")
		return false
	}
	defer closefd(int32(fd))
	b := []byte(helper)
	if write1(fd, unsafe.Pointer(&b[0]), int32(len(b))) != int32(len(b)) {
		cdlErr("dlopen: cannot write the helper")
		return false
	}
	var prog, interp cdlElf
	var interpPath [256]byte
	if !prog.load(int32(fd), interpPath[:]) {
		cdlErr("dlopen: cannot map the helper")
		return false
	}
	ifd := open(&interpPath[0], 0x80000 /* O_CLOEXEC */, 0)
	if ifd < 0 {
		cdlErr("dlopen: cannot open the dynamic loader")
		return false
	}
	ok := interp.load(ifd, nil)
	closefd(ifd)
	if !ok {
		cdlErr("dlopen: cannot map the dynamic loader")
		return false
	}

	// The initial stack: argc, argv, envp, auxv; argv[1] is where to
	// call back, in decimal.
	const stackSize = 128 << 10
	m, err := mmap(nil, stackSize, _PROT_READ|_PROT_WRITE, _MAP_ANON|_MAP_PRIVATE, -1, 0)
	if err != 0 {
		cdlErr("dlopen: cannot allocate the helper's stack")
		return false
	}
	top := uintptr(m) + stackSize
	// Strings at the top: argv[1] and AT_RANDOM's bytes.
	strs := top - 64
	cb := abi.FuncPCABI0(cdlCallback)
	var dec [24]byte
	i := len(dec) - 1
	for v := cb; ; v /= 10 {
		dec[i] = byte('0' + v%10)
		if v < 10 {
			break
		}
		i--
	}
	arg1 := strs
	copy(unsafe.Slice((*byte)(unsafe.Pointer(arg1)), 24), dec[i:])
	*(*byte)(unsafe.Pointer(arg1 + uintptr(len(dec)-i))) = 0
	random := strs + 32
	for j := uintptr(0); j < 16; j++ {
		*(*byte)(unsafe.Pointer(random + j)) = byte(j + 1)
	}

	var words []uintptr
	push := func(v ...uintptr) { words = append(words, v...) }
	push(2, uintptr(unsafe.Pointer(argv_index(argv, 0))), arg1, 0)
	for j := int32(0); ; j++ {
		e := argv_index(argv, argc+1+j)
		push(uintptr(unsafe.Pointer(e)))
		if e == nil {
			break
		}
	}
	aux := func(k uintptr) (uintptr, bool) {
		for j := 0; j+1 < len(auxv); j += 2 {
			if auxv[j] == k {
				return auxv[j+1], true
			}
		}
		return 0, false
	}
	for _, k := range []uintptr{33 /* AT_SYSINFO_EHDR */, 16 /* AT_HWCAP */, 26 /* AT_HWCAP2 */, 15 /* AT_PLATFORM */, 31 /* AT_EXECFN */, 51 /* AT_MINSIGSTKSZ */} {
		if v, ok := aux(k); ok && v != 0 {
			push(k, v)
		}
	}
	if v, ok := aux(25); ok && v != 0 {
		random = v
	}
	ids := func(nr uintptr) uintptr { r, _, _ := linux.Syscall6(nr, 0, 0, 0, 0, 0, 0); return r }
	push(23, 0, // AT_SECURE
		25, random, // AT_RANDOM
		17, 100, // AT_CLKTCK
		14, ids(108), 13, ids(104), 12, ids(107), 11, ids(102), // AT_EGID, AT_GID, AT_EUID, AT_UID
		6, physPageSize, // AT_PAGESZ
		7, interp.base, // AT_BASE
		8, 0, // AT_FLAGS
		9, prog.base+uintptr(prog.eh.entry), // AT_ENTRY
		5, uintptr(prog.eh.phnum), // AT_PHNUM
		4, uintptr(prog.eh.phentsize), // AT_PHENT
		3, prog.base+uintptr(prog.eh.phoff), // AT_PHDR
		0, 0) // AT_NULL
	sp := (strs - uintptr(len(words))*8) &^ 15
	copy(unsafe.Slice((*uintptr)(unsafe.Pointer(sp)), len(words)), words)

	cdlCtx.sp = sp
	cdlCtx.entry = interp.base + uintptr(interp.eh.entry)
	mp := acquirem()
	cdlCtx.gofs = cdlGoFS(mp)
	// No signal is to be handled while the helper runs with its libc's
	// thread pointer, and the threads it starts take this mask: Go's
	// handlers never run on them.
	var old sigset
	all := sigset_all
	sigprocmask(_SIG_SETMASK, &all, &old)
	var f cNativeFrame
	f.fn = abi.FuncPCABI0(cdlLaunch)
	f.ints[0] = uintptr(unsafe.Pointer(&cdlCtx))
	c23NativeCall(&f)
	sigprocmask(_SIG_SETMASK, &old, nil)
	releasem(mp)
	if f.r0 != 1 || cdlCtx.ftls == 0 {
		cdlErr("dlopen: the helper did not call back")
		return false
	}
	cdl.dlopen, cdl.dlsym, cdl.dlclose, cdl.dlerror = cdlCtx.ptrs[0], cdlCtx.ptrs[1], cdlCtx.ptrs[2], cdlCtx.ptrs[3]
	cdl.pool, cdl.tcbCreate = cdlCtx.ptrs[4], cdlCtx.ptrs[5]
	cdl.mainTLS = cdlCtx.ftls
	if mp := getg().m; helper == cdlHelperMusl && *(*uint32)(unsafe.Pointer(cdlCtx.ftls + cdlMuslTID)) == uint32(mp.procid) {
		cdl.tidOff = cdlMuslTID // (as the helper's main thread says)
	}
	cdl.next.Store(1) // slot 0 is the helper's main thread's
	cdl.tcbSema = 1
	return true
}

// cdlExists reports whether the file at path, a C string, exists.
func cdlExists(path string) bool {
	fd := open(&[]byte(path)[0], 0x80000, 0)
	if fd < 0 {
		return false
	}
	closefd(fd)
	return true
}

// cdlHasGlibc reports whether the host has glibc, libc.so.6 and next to
// it libdl.so.2, which the glibc helper (of glibc 2.17) links.
func cdlHasGlibc() bool {
	for _, d := range []string{"/lib/x86_64-linux-gnu", "/usr/lib/x86_64-linux-gnu", "/lib64", "/usr/lib64", "/usr/lib", "/lib"} {
		if cdlExists(d+"/libc.so.6\x00") && cdlExists(d+"/libdl.so.2\x00") {
			return true
		}
	}
	return cdlExists("/etc/NIXOS\x00") && cdlExists("/lib64/ld-linux-x86-64.so.2\x00")
}

// The parts of an ELF file's header that are looked at.
type cdlEhdr struct {
	ident     [16]byte
	typ       uint16
	machine   uint16
	version   uint32
	entry     uint64
	phoff     uint64
	shoff     uint64
	flags     uint32
	ehsize    uint16
	phentsize uint16
	phnum     uint16
	shentsize uint16
	shnum     uint16
	shstrndx  uint16
}

type cdlPhdr struct {
	typ    uint32
	flags  uint32
	off    uint64
	vaddr  uint64
	paddr  uint64
	filesz uint64
	memsz  uint64
	align  uint64
}

// A cdlElf is a program mapped into the process.
type cdlElf struct {
	eh   cdlEhdr
	ph   [25]cdlPhdr
	base uintptr
}

func cdlPread(fd int32, p unsafe.Pointer, n, off uintptr) bool {
	r, _, e := linux.Syscall6(17 /* pread64 */, uintptr(fd), uintptr(p), n, off, 0, 0)
	return e == 0 && r == n
}

// load maps the program that fd holds, and puts the path of its
// interpreter in interp if it has one.
func (l *cdlElf) load(fd int32, interp []byte) bool {
	if !cdlPread(fd, unsafe.Pointer(&l.eh), unsafe.Sizeof(l.eh), 0) ||
		string(l.eh.ident[:4]) != "\x7fELF" || l.eh.ident[4] != 2 || l.eh.machine != 62 /* EM_X86_64 */ ||
		int(l.eh.phnum) > len(l.ph) {
		return false
	}
	if !cdlPread(fd, unsafe.Pointer(&l.ph[0]), uintptr(l.eh.phnum)*unsafe.Sizeof(l.ph[0]), uintptr(l.eh.phoff)) {
		return false
	}
	pagesz := uint64(physPageSize)
	minva, maxva := ^uint64(0), uint64(0)
	for i := 0; i < int(l.eh.phnum); i++ {
		p := &l.ph[i]
		if p.typ == 1 /* PT_LOAD */ {
			minva = min(minva, p.vaddr&^(pagesz-1))
			maxva = max(maxva, p.vaddr+p.memsz)
		}
	}
	if minva != 0 || maxva == 0 {
		return false // not position-independent
	}
	b, err := mmap(nil, uintptr(maxva), 0, _MAP_PRIVATE|_MAP_ANON, -1, 0)
	if err != 0 {
		return false
	}
	base := uintptr(b)
	for i := 0; i < int(l.eh.phnum); i++ {
		p := &l.ph[i]
		switch p.typ {
		case 1: // PT_LOAD
			skew := p.vaddr & (pagesz - 1)
			off := p.off - skew
			a := p.vaddr + p.filesz
			bb := (a + pagesz - 1) &^ (pagesz - 1)
			c := p.vaddr + p.memsz
			prot := int32(0)
			if p.flags&4 != 0 {
				prot |= _PROT_READ
			}
			if p.flags&2 != 0 {
				prot |= _PROT_WRITE
			}
			if p.flags&1 != 0 {
				prot |= _PROT_EXEC
			}
			prot1 := prot
			if bb > a {
				prot1 = (prot1 | _PROT_WRITE) &^ _PROT_EXEC
			}
			if _, err := mmap(unsafe.Pointer(base+uintptr(p.vaddr-skew)), uintptr(skew+p.filesz), prot1, _MAP_FIXED|_MAP_PRIVATE, fd, uint32(off)); err != 0 {
				return false
			}
			if bb > a {
				memclrNoHeapPointers(unsafe.Pointer(base+uintptr(a)), uintptr(bb-a))
			}
			if c > bb {
				if _, err := mmap(unsafe.Pointer(base+uintptr(bb)), uintptr(c-bb), prot, _MAP_FIXED|_MAP_PRIVATE|_MAP_ANON, -1, 0); err != 0 {
					return false
				}
			}
			if prot1 != prot {
				if r, _ := mprotect(unsafe.Pointer(base+uintptr(p.vaddr-skew)), uintptr(skew+p.filesz), prot); r != 0 {
					return false
				}
			}
		case 3: // PT_INTERP
			if interp != nil {
				if p.filesz >= uint64(len(interp)) || !cdlPread(fd, unsafe.Pointer(&interp[0]), uintptr(p.filesz), uintptr(p.off)) {
					return false
				}
				interp[p.filesz] = 0
			}
		}
	}
	l.base = base
	return true
}

// cdlNewTLS returns a thread pointer of the libraries' libc for an M
// that has none: one that an M was given and did not keep, a parked
// thread's of the helper's, or a new one's. It may block.
func cdlNewTLS() uintptr {
	if !cdlSetup() {
		throw("dlopen: a library's function is called with no libc to run it")
	}
	lock(&cdl.spareLock)
	if n := len(cdl.spare); n > 0 {
		tls := cdl.spare[n-1]
		cdl.spare = cdl.spare[:n-1]
		unlock(&cdl.spareLock)
		return tls
	}
	unlock(&cdl.spareLock)
	if slot := cdl.next.Add(1) - 1; slot < cdlPoolSize {
		if tls := (*[cdlPoolSize]uintptr)(unsafe.Pointer(cdl.pool))[slot]; tls != 0 {
			return tls
		}
	}
	// A parked thread of its own, which the helper makes in the
	// context of its main thread's thread pointer, otherwise unused:
	// one at a time, the goroutines that wait for it parked (not with
	// a runtime lock held across the call, whose waiters would keep
	// their Ps from the call's return).
	semacquire(&cdl.tcbSema)
	var f cNativeFrame
	f.fn = cdl.tcbCreate
	f.foreign = 1
	f.fixedTLS = cdl.mainTLS
	c23NativeCall(&f)
	semrelease(&cdl.tcbSema)
	if f.r0 == 0 {
		throw("dlopen: no thread pointer for a library's libc")
	}
	return f.r0
}

// cdlMuslTID is where musl keeps a thread's id from its thread pointer
// (struct pthread, on amd64): what its gettid and its mutexes say of a
// thread, which is the parked thread's that the thread pointer is of.
const cdlMuslTID = 6 * 8

// cdlOwnTLS makes tls the thread pointer of mp, by its thread's id.
func cdlOwnTLS(mp *m, tls uintptr) {
	if cdl.tidOff != 0 {
		*(*uint32)(unsafe.Pointer(tls + cdl.tidOff)) = uint32(mp.procid)
	}
	mp.cForeignTLS = tls
}

// cdlPutTLS keeps tls, which an M was given and did not take, for the
// next.
func cdlPutTLS(tls uintptr) {
	lock(&cdl.spareLock)
	cdl.spare = append(cdl.spare, tls)
	unlock(&cdl.spareLock)
}

// cdlGoFS returns what Go keeps in FS on mp, the thread pointer that
// settls set, or 0 if FS is the thread's libc's (runtime/cgo's threads),
// which is then read where it is switched.
func cdlGoFS(mp *m) uintptr {
	if iscgo {
		return 0
	}
	return uintptr(unsafe.Pointer(&mp.tls[0])) + 8 // settls's
}

// cdlCall calls fn, a function of the helper's libc, with up to three
// arguments.
func cdlCall(fn uintptr, a ...uintptr) uintptr {
	var f cNativeFrame
	f.fn = fn
	copy(f.ints[:], a)
	f.foreign = 1
	c23NativeCall(&f)
	return f.r0
}

// c23Dlopen is dlopen(3), path a C string.
//
//go:linkname c23Dlopen
func c23Dlopen(path *byte, mode int32) uintptr {
	if !cdlSetup() {
		return 0
	}
	return cdlCall(cdl.dlopen, uintptr(unsafe.Pointer(path)), uintptr(mode))
}

// c23Dlsym is dlsym(3).
//
//go:linkname c23Dlsym
func c23Dlsym(handle uintptr, name *byte) uintptr {
	if !cdlSetup() {
		return 0
	}
	return cdlCall(cdl.dlsym, handle, uintptr(unsafe.Pointer(name)))
}

// c23Dlclose is dlclose(3).
//
//go:linkname c23Dlclose
func c23Dlclose(handle uintptr) int32 {
	if !cdlSetup() {
		return -1
	}
	return int32(cdlCall(cdl.dlclose, handle))
}

// c23Dlerror is dlerror(3): a C string, or nil.
//
//go:linkname c23Dlerror
func c23Dlerror() *byte {
	if !cdlSetup() {
		e := cdl.errmsg
		return e
	}
	return (*byte)(unsafe.Pointer(cdlCall(cdl.dlerror)))
}
