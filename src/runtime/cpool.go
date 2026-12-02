// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"internal/goarch"
	"internal/runtime/atomic"
	"unsafe"
)

// The pools of C's large variables that are moved to the heap.
//
// A variable of C's lives as long as its block, and its function's call
// at most: an object that a pointer to it keeps after that is one that C
// does not have. So a large variable of C's that escape analysis moves
// to the heap (an object passed to a virtual function, whose callee the
// compiler cannot see) need not be a new object each time its
// declaration is reached: the compiler takes it from a pool of its
// declaration's (c23PoolGet), allocates it if the pool has none, and
// gives it back cleared when the function returns (c23PoolPut), as the
// stack of native code is used again. A pointer that a program keeps
// past the variable's life is to an object of the variable's type all
// the same, which is still allocated: the memory is not another's.
//
// Each declaration has a uint32 in the program's data, its site, which
// is 0 until the declaration is first reached and then the number of its
// pool.

// cPoolSlots is how many objects a pool keeps: as many as are given back
// at once, by the calls that run at the same time.
const cPoolSlots = 8

type cPool struct {
	p [cPoolSlots]atomic.UnsafePointer
}

const cPoolChunk = 1 << 10

var cPools struct {
	lock   mutex
	n      uint32
	chunks [1 << 12]atomic.Pointer[[cPoolChunk]cPool]
}

// cPoolOf returns the pool of the site.
func cPoolOf(site *uint32) *cPool {
	id := atomic.Load(site)
	if id == 0 {
		id = cPoolNew(site)
		if id == 0 {
			return nil
		}
	}
	i := id - 1
	return &cPools.chunks[i/cPoolChunk].Load()[i%cPoolChunk]
}

// cPoolNew gives the site a pool, or returns 0 if there are no more.
func cPoolNew(site *uint32) uint32 {
	// A chunk is allocated before the lock, which the allocator may
	// not be called with.
	var spare *[cPoolChunk]cPool
	for {
		lock(&cPools.lock)
		if id := atomic.Load(site); id != 0 {
			unlock(&cPools.lock)
			return id
		}
		c := cPools.n / cPoolChunk
		if c >= uint32(len(cPools.chunks)) {
			unlock(&cPools.lock)
			return 0
		}
		if cPools.chunks[c].Load() == nil {
			if spare == nil {
				unlock(&cPools.lock)
				spare = new([cPoolChunk]cPool)
				continue
			}
			cPools.chunks[c].Store(spare)
		}
		cPools.n++
		id := cPools.n
		atomic.Store(site, id)
		unlock(&cPools.lock)
		return id
	}
}

// c23PoolGet returns the object of the variable whose declaration has
// the site, of size bytes: old, cleared, if the declaration was reached
// before in this call of the function (in C, the same object), else one
// that the pool has, which is cleared, else nil, and the compiled code
// allocates one.
func c23PoolGet(site *uint32, old unsafe.Pointer, size uintptr) unsafe.Pointer {
	if old != nil {
		cPoolClear(old, size)
		return old
	}
	pool := cPoolOf(site)
	if pool == nil {
		return nil
	}
	for i := range pool.p {
		if p := pool.p[i].Load(); p != nil && pool.p[i].CompareAndSwap(p, nil) {
			return p
		}
	}
	return nil
}

// c23PoolPut gives p, the object of a variable whose declaration has the
// site, of size bytes, back to the pool as the function returns: cleared,
// so that what it pointed to is not kept. A pool that is full lets it go.
func c23PoolPut(site *uint32, p unsafe.Pointer, size uintptr) {
	if p == nil {
		return
	}
	cPoolClear(p, size)
	pool := cPoolOf(site)
	if pool == nil {
		return
	}
	for i := range pool.p {
		if pool.p[i].Load() == nil && pool.p[i].CompareAndSwap(nil, p) {
			return
		}
	}
}

// cPoolClear clears the size bytes at p, an object of a pool: with the
// barrier for the pointers that its whole words may hold (a char array
// may end it on a byte).
func cPoolClear(p unsafe.Pointer, size uintptr) {
	if words := alignDown(size, goarch.PtrSize); words != 0 && !shareClear(p, words) {
		bulkBarrierPreWrite(uintptr(p), 0, words, nil)
	}
	memclrNoHeapPointers(p, size)
}
