// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot && !thasm

package runtime

import "unsafe"

// The memory of a GOOS=godot program of a machine's own instructions is
// the engine's allocator's (gohost_alloc: zeros, a page's multiple, and
// the program's from then on), since an engine is on systems that have
// nothing else for a program: no addresses that are kept without being
// memory, none of its choice, no pages to give back or to forbid. What
// the runtime frees is kept here, in order of address, for what it asks
// next, as on the systems that only have a break to move (mem_sbrk.go,
// which this follows).
//
// The heap's arenas are parts of blocks of memHeapBlock or more, since an
// arena is at a multiple of its size and the allocator's memory is where
// it is: the rest of a block is the next arenas. The addresses of the
// heap are the 1<<heapAddrBits bytes around the first block
// (arenaBaseOffset, which is zero if that has all of them from zero):
// an allocator's blocks are near each other, and one that is not is of
// no use to the heap.

const (
	godotNative = 1
	heapSmall   = 1

	isSbrkPlatform = true

	// memHeapBlock is what the heap asks of the engine at least.
	memHeapBlock = 32 << 20
)

// arenaBaseOffset is the address that the heap's addresses are counted
// from (malloc.go). memInit sets it, before the heap is initialized.
var arenaBaseOffset uintptr

var memlock mutex

type memHdr struct {
	next memHdrPtr
	size uintptr
}

var memFreelist memHdrPtr // sorted in ascending order

type memHdrPtr uintptr

func (p memHdrPtr) ptr() *memHdr   { return (*memHdr)(unsafe.Pointer(p)) }
func (p *memHdrPtr) set(x *memHdr) { *p = memHdrPtr(unsafe.Pointer(x)) }

func memRound(p uintptr) uintptr {
	return alignUp(p, physPageSize)
}

// memInHeap reports whether the n bytes at p are addresses of the heap's.
func memInHeap(p, n uintptr) bool {
	return p >= arenaBaseOffset && p-arenaBaseOffset <= 1<<heapAddrBits-n
}

// memAllocNoGrow returns n bytes of the free memory at a multiple of
// align (a power of two) if there are any, which are the heap's addresses
// if heap. n is a multiple of the page size.
func memAllocNoGrow(n, align uintptr, heap bool) unsafe.Pointer {
	var prevp *memHdr
	for p := memFreelist.ptr(); p != nil; p = p.next.ptr() {
		base, size := uintptr(unsafe.Pointer(p)), p.size
		// (From the end, which leaves the start, with its header,
		// where it is.)
		start := alignDown(base+size-n, align)
		if size < n || start < base || heap && !memInHeap(start, n) {
			prevp = p
			continue
		}
		tail := base + size - (start + n)
		if start == base {
			if prevp != nil {
				prevp.next = p.next
			} else {
				memFreelist = p.next
			}
			*p = memHdr{}
		} else {
			p.size = start - base
		}
		if tail > 0 {
			memFree(unsafe.Pointer(start+n), tail, true)
		}
		return unsafe.Pointer(start)
	}
	return nil
}

// memGrow has n bytes or more of the engine's be free memory, and
// reports whether it has.
func memGrow(n uintptr) bool {
	p := hostAlloc(n)
	if p == nil {
		return false
	}
	memFree(p, n, true)
	return true
}

func memAlloc(n uintptr) unsafe.Pointer {
	n = memRound(n)
	if p := memAllocNoGrow(n, physPageSize, false); p != nil {
		return p
	}
	if !memGrow(n) {
		return nil
	}
	return memAllocNoGrow(n, physPageSize, false)
}

// memFree has the n bytes at ap be free memory: zeroed says that they
// are zero already (and are not written, but for the header).
func memFree(ap unsafe.Pointer, n uintptr, zeroed bool) {
	n = memRound(n)
	if !zeroed {
		memclrNoHeapPointers(ap, n)
	}
	bp := (*memHdr)(ap)
	bp.size = n
	bpn := uintptr(ap)
	if memFreelist == 0 {
		bp.next = 0
		memFreelist.set(bp)
		return
	}
	p := memFreelist.ptr()
	if bpn < uintptr(unsafe.Pointer(p)) {
		memFreelist.set(bp)
		if bpn+bp.size == uintptr(unsafe.Pointer(p)) {
			bp.size += p.size
			bp.next = p.next
			*p = memHdr{}
		} else {
			bp.next.set(p)
		}
		return
	}
	for ; p.next != 0; p = p.next.ptr() {
		if bpn > uintptr(unsafe.Pointer(p)) && bpn < uintptr(unsafe.Pointer(p.next)) {
			break
		}
	}
	if bpn+bp.size == uintptr(unsafe.Pointer(p.next)) {
		bp.size += p.next.ptr().size
		bp.next = p.next.ptr().next
		*p.next.ptr() = memHdr{}
	} else {
		bp.next = p.next
	}
	if uintptr(unsafe.Pointer(p))+p.size == bpn {
		p.size += bp.size
		p.next = bp.next
		*bp = memHdr{}
	} else {
		p.next.set(bp)
	}
}

// memInit asks the engine for the heap's first block, which says where
// the heap's addresses are. osinit calls it.
func memInit() {
	p := uintptr(hostAlloc(memHeapBlock))
	if p == 0 {
		throw("runtime: the engine has no memory for the heap")
	}
	if half := uintptr(1) << (heapAddrBits - 1); p >= half {
		arenaBaseOffset = alignDown(p, heapArenaBytes) - half
	}
	minOffAddr = offAddr{arenaBaseOffset}
	maxOffAddr = offAddr{(1<<heapAddrBits - 1) + arenaBaseOffset}
	memFree(unsafe.Pointer(p), memHeapBlock, true)
}

func sysAllocOS(n uintptr, _ string) unsafe.Pointer {
	var p uintptr
	systemstack(func() {
		lock(&memlock)
		p = uintptr(memAlloc(n))
		unlock(&memlock)
	})
	return unsafe.Pointer(p)
}

func sysFreeOS(v unsafe.Pointer, n uintptr) {
	if v == nil {
		return
	}
	systemstack(func() {
		lock(&memlock)
		memFree(v, n, false)
		unlock(&memlock)
	})
}

func sysUnusedOS(v unsafe.Pointer, n uintptr) {}

func sysUsedOS(v unsafe.Pointer, n uintptr) {}

func sysHugePageOS(v unsafe.Pointer, n uintptr) {}

func sysNoHugePageOS(v unsafe.Pointer, n uintptr) {}

func sysHugePageCollapseOS(v unsafe.Pointer, n uintptr) {}

func sysMapOS(v unsafe.Pointer, n uintptr, _ string) {}

func sysFaultOS(v unsafe.Pointer, n uintptr) {}

func sysReserveOS(v unsafe.Pointer, n uintptr, _ string) unsafe.Pointer {
	if v != nil {
		// (There is no memory at an address of the program's choice.)
		return nil
	}
	return sysAllocOS(n, "")
}

func sysReserveAlignedSbrk(size, align uintptr) (unsafe.Pointer, uintptr) {
	var p uintptr
	systemstack(func() {
		lock(&memlock)
		size = memRound(size)
		p = uintptr(memAllocNoGrow(size, align, true))
		if p == 0 && memGrow(max(size+align, memHeapBlock)) {
			p = uintptr(memAllocNoGrow(size, align, true))
		}
		unlock(&memlock)
	})
	if p == 0 {
		return nil, 0
	}
	return unsafe.Pointer(p), size
}

func needZeroAfterSysUnusedOS() bool {
	return true
}
