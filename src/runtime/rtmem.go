// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"internal/goarch"
	"internal/runtime/atomic"
	"unsafe"
)

// The memory that is the runtime's own (doc/gd/unsafe.md).
//
// A pointer that a program makes of an integer, with nothing that says
// where the integer came from, is one to memory that is not Go's: what
// the system returned, a file that was mapped, a device. That is what
// such a conversion is for, and nothing bounds it. It is not for the
// memory that the runtime keeps for itself outside the objects of the
// heap: the bitmaps and the spans of the heap, the stacks of the
// goroutines and of the threads, the tables of the program. A pointer
// to those would be a pointer to everything.
//
// So the runtime knows what is its own: the address space of the heap
// (heapArenaOf), the modules of the program, and what it asked the
// system for besides (rtMem, which sysAlloc and sysMap add to and
// sysFree takes from: an address that is only reserved is no memory).

// rtMem is the memory that the runtime asked the system for outside the
// heap's address space. A range is counted and then written, and one
// that is given back is made empty: a reader needs no lock. If there are more than it has room
// for, every address that is not known otherwise is taken for one.
var rtMem struct {
	n    atomic.Uint32
	full atomic.Bool
	r    [1 << 13]struct{ lo, hi atomic.Uintptr }
}

// rtMemAdd says that the n bytes at p are the runtime's.
//
//go:nosplit
func rtMemAdd(p unsafe.Pointer, n uintptr) {
	if p == nil || n == 0 {
		return
	}
	// What the system gives next is mostly next to what it gave
	// before: a range that the bytes begin or end at grows by them.
	// (Two that meet stay two.)
	lo, hi := uintptr(p), uintptr(p)+n
	cnt := min(rtMem.n.Load(), uint32(len(rtMem.r)))
	for i := uint32(0); i < cnt; i++ {
		r := &rtMem.r[i]
		if r.hi.Load() == lo && lo != 0 && r.hi.CompareAndSwap(lo, hi) {
			return
		}
		if r.lo.Load() == hi && r.lo.CompareAndSwap(hi, lo) {
			return
		}
	}
	// A range that was given back whole leaves its slot empty: one
	// is taken again, or a program that maps and unmaps memory for
	// as long as it runs (the metadata of large objects) fills the
	// table. The low end is claimed first; until the high end is
	// stored the range is empty to a reader.
	for i := uint32(0); i < cnt; i++ {
		r := &rtMem.r[i]
		if r.hi.Load() == 0 && r.lo.CompareAndSwap(0, lo) {
			r.hi.Store(hi)
			return
		}
	}
	i := rtMem.n.Add(1) - 1
	if i >= uint32(len(rtMem.r)) {
		rtMem.full.Store(true)
		return
	}
	rtMem.r[i].lo.Store(uintptr(p))
	rtMem.r[i].hi.Store(uintptr(p) + n)
}

// rtMemRemove says that the n bytes at p were given back to the system:
// what the system maps there next is not the runtime's. A range that
// they are the start or the end of is made shorter, and any other that
// they are part of is forgotten whole.
//
//go:nosplit
func rtMemRemove(p unsafe.Pointer, n uintptr) {
	lo, hi := uintptr(p), uintptr(p)+n
	cnt := min(rtMem.n.Load(), uint32(len(rtMem.r)))
	for i := uint32(0); i < cnt; i++ {
		r := &rtMem.r[i]
		rlo, rhi := r.lo.Load(), r.hi.Load()
		switch {
		case rhi <= lo || hi <= rlo:
		case lo <= rlo && rhi <= hi, rlo < lo && hi < rhi:
			r.hi.Store(0)
			r.lo.Store(0)
		case lo <= rlo:
			r.lo.Store(hi)
		default:
			r.hi.Store(lo)
		}
	}
}

// cNativeOwned reports whether a is an address of memory that native
// code owns: what a library that was loaded allocated, its data, what
// the system mapped for it. It is in nothing of Go's: no object of the
// heap, no variable of a stack or the program's data, nothing that the
// runtime keeps for itself, not the shadow. A pointer of C's can only
// have such an address if native code gave it (one made from an
// integer is poisoned). Its bounds are its mapping's (cNativeExtent).
func cNativeOwned(a uintptr) bool {
	if a < minLegalPointer || uint64(a) >= 1<<47 {
		return false
	}
	if uint64(a)-cShadowBase < cShadowBytes {
		return false
	}
	if _, _, kind := cObjectOf(a); kind != cObjNone {
		return false
	}
	return !rtMemOwned(a) && !rtProcOwned(a) && !rtMem.full.Load()
}

// rtProcOwned reports whether a is an address of what the process had
// when it started, which is no library's and which the runtime did not
// ask for: the first thread's stack, where the system put the arguments,
// the environment and the auxiliary vector, and where m0's g0 runs, with
// what the system maps above it (the vdso and its data); and the shadow
// of C's memory. An integer that is such an address is no pointer that C
// was given (c23IntPtr), and it is not native code's memory
// (cNativeOwned): a program read the stack's addresses from
// /proc/self/maps and stored through them.
//
// The stack is taken to be the 8 MB below the arguments (it grows down
// from them, and the runtime uses little of it) and what is above them:
// the system maps what libraries ask for below the room that it leaves
// for the stack to grow.
func rtProcOwned(a uintptr) bool {
	if uint64(a)-cShadowBase < cShadowBytes {
		return true
	}
	if rtVdsoOwned(a) {
		return true
	}
	t := uintptr(unsafe.Pointer(argv))
	if t == 0 || goarch.PtrSize < 8 {
		return false
	}
	const below, above = 8 << 20, 1 << 30
	return t-below <= a && a-t < above
}

// rtMemNext returns the first address from a to end that is Go's (as
// rtMemOwned has it), or end.
func rtMemNext(a, end uintptr) uintptr {
	if uint64(a) < cShadowBase+cShadowBytes && cShadowBase < uint64(end) {
		end = max(a, uintptr(cShadowBase))
	}
	for datap := &firstmoduledata; datap != nil; datap = datap.next {
		if datap.etext < end && a < datap.end {
			end = max(a, datap.etext)
		}
	}
	n := min(rtMem.n.Load(), uint32(len(rtMem.r)))
	for i := uint32(0); i < n; i++ {
		if lo, hi := rtMem.r[i].lo.Load(), rtMem.r[i].hi.Load(); lo < end && a < hi {
			end = max(a, lo)
		}
	}
	for h := alignDown(a, heapArenaBytes); h < end; h += heapArenaBytes {
		if heapArenaOf(h) != nil {
			end = max(a, h)
			break
		}
	}
	return end
}

// rtMemOwned reports whether a is an address of memory that the runtime
// keeps for itself, or of the program's own tables and data: not of an
// object of the heap that is allocated, nor of a variable, which the
// caller looked for first.
func rtMemOwned(a uintptr) bool {
	if heapArenaOf(a) != nil {
		// The heap's address space: a span that is not of objects
		// (a stack, what the allocator keeps), or pages that are
		// free.
		return true
	}
	// (Not the program's code: the address of a function is a pointer
	// that programs compare and pass on, and nothing is stored there.)
	for datap := &firstmoduledata; datap != nil; datap = datap.next {
		if datap.etext <= a && a < datap.end {
			return true
		}
	}
	n := min(rtMem.n.Load(), uint32(len(rtMem.r)))
	for i := uint32(0); i < n; i++ {
		if hi := rtMem.r[i].hi.Load(); rtMem.r[i].lo.Load() <= a && a < hi {
			return true
		}
	}
	return rtMem.full.Load()
}
