// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"internal/abi"
	"internal/goarch"
	"internal/runtime/atomic"
	"unsafe"
)

// The virtual functions of a class of C++ are the methods of a Go type,
// and the word of an object that says which class it is of says where a
// table is (cVirtTable, c23.VTable) that has the table of an interface
// (an itab): a virtual call is a call of a method of the interface
// value that the itab and the object are (c23.Virtual).
//
// An interface value of Go's is safe because nothing but the compiler
// writes its two words. An object's table is in memory that the program
// has: a copy of another object's bytes over it, or the memory being
// used for something else, would make the functions of one class run on
// an object of another. Three things keep that from happening.
//
// The word says itself whether its table is known to be of a class that
// the object is, as the object's words are claimed: it is then the
// table's value, and otherwise that value with cVirtTag, which a call
// sees in the word that it has to load anyway. Only a constructor, whose
// object is of its class, and c23VirtCheck store the value without the
// bit. c23VirtCheck is what a call that finds the bit asks: the table
// is one of the program's and the object converts to its class, as any
// pointer is converted. Everything else that puts a table in a word
// puts the bit on it: a copy (c23Memmove1), a store through a pointer
// to a pointer (c23PtrStore), a word that held it as something else and
// is claimed for a table (cClaimWord, cConvProbeElem). And when the
// words of an object are claimed for something else, the tables in the
// object get the bit (cRepair), since what they were checked against
// is gone. A table is recognised by its value: all are in one region
// that nothing else is in, so no type has to be known where words are
// copied.
//
// That leaves a table of a class that the object is, called through a
// pointer to another class that the memory is also good for: two
// classes that are laid out alike. A table lists the classes that its
// class is derived from, itself last (display), and a call compares the
// entry at the depth of its own class with that class: one more load.
// The functions of a class's table begin with its base's, with the
// base's types, so a table that has the call's class in its list has a
// function of the call's type in the entry that is called.
//
// And the tables are the runtime's: the program can read the word of
// an object as a pointer to anything, and must not store through what
// it reads. So a table's value is its address with cPoison, a pointer
// that the program was not given: a load or a store through it faults,
// a conversion leaves it as it is, and c23.Virtual, which knows what it
// is, takes the bit off. The address as an integer is no pointer
// either (c23IntPtr).

// cVirtTag is the bit of a table's address in a word: the table has
// not been checked against the object since the word was written.
const cVirtTag = 1

// cVirtDepth is how many classes a table lists.
const cVirtDepth = 29

// cVirtTable is a table of virtual functions: c23.VTable.
type cVirtTable struct {
	itab    unsafe.Pointer // of the interface of the class's virtual functions, and the type that has them for methods
	elem    *_type         // what an object with the table is: the class's struct, or the struct of the base that the table is for a part of
	n       uintptr        // the classes in display
	display [cVirtDepth]unsafe.Pointer
}

// cVirtSize is how much address space the tables have.
const cVirtSize = (1 << 30) * (goarch.PtrSize / 8)

// The tables: all in one region, so that an address says that it is one.
var cVirt struct {
	lock   mutex
	lo     uintptr        // the region
	next   atomic.Uintptr // the first address that no table is at
	mapped uintptr
}

// cVirtElem is the type of c23.VTable, once the program has a table.
var cVirtElem *_type

// cVirtWord reports whether a word of class c and id is one for a
// table: a pointer to a c23.VTable.
func cVirtWord(c, id uint32) bool {
	if c != cTyped || id == 0 || id >= cGoID || cVirtElem == nil {
		return false
	}
	t := cTypeOf(id)
	return t != nil && t.Kind() == abi.Pointer && (*ptrtype)(unsafe.Pointer(t)).Elem == cVirtElem
}

// cVirtIs reports whether v, with no tag, is the address of a table.
//
//go:nosplit
func cVirtIs(v uintptr) bool {
	lo := cVirt.lo
	return lo != 0 && v >= lo && v < cVirt.next.Load() && (v-lo)%unsafe.Sizeof(cVirtTable{}) == 0
}

// cVirtIn reports whether v is an address in the tables' region.
//
//go:nosplit
func cVirtIn(v uintptr) bool {
	lo := cVirt.lo
	return lo != 0 && v-lo < cVirtSize
}

// cVirtValue reports whether v is what a word that holds a table
// holds: the address of one with cPoison, with the tag or not.
//
//go:nosplit
func cVirtValue(v uintptr) bool {
	lo := cVirt.lo
	return lo != 0 && v&^cVirtTag-cPoison-lo < cVirtSize
}

// c23VirtRegister makes the table of the objects of type elem whose
// functions are the methods of itab, of a class that is derived from
// the classes of chain, the first base first and itself last: each is
// the type of the interface of its virtual functions. vtable is the
// type of c23.VTable.
//
//go:linkname c23VirtRegister
func c23VirtRegister(itab unsafe.Pointer, elem, vtable *_type, chain []unsafe.Pointer) unsafe.Pointer {
	if len(chain) > cVirtDepth {
		throw("a class of C++ with virtual functions is derived from too many, one from the other")
	}
	const size = unsafe.Sizeof(cVirtTable{})
	lock(&cVirt.lock)
	cVirtElem = vtable
	if cVirt.lo == 0 {
		v := sysReserve(nil, cVirtSize, "C++ tables")
		if v == nil {
			throw("out of address space for the tables of C++'s virtual functions")
		}
		cVirt.next.Store(uintptr(v))
		cVirt.mapped = uintptr(v)
		cVirt.lo = uintptr(v)
	}
	a := cVirt.next.Load()
	if a+size > cVirt.lo+cVirtSize {
		throw("too many tables of C++'s virtual functions")
	}
	if a+size > cVirt.mapped {
		const chunk = 1 << 20
		sysMap(unsafe.Pointer(cVirt.mapped), chunk, &memstats.other_sys, "C++ tables")
		sysUsed(unsafe.Pointer(cVirt.mapped), chunk, chunk)
		cVirt.mapped += chunk
	}
	t := (*cVirtTable)(unsafe.Pointer(a))
	t.itab = itab
	t.elem = elem
	t.n = uintptr(len(chain))
	copy(t.display[:], chain)
	cVirt.next.Store(a + size)
	unlock(&cVirt.lock)
	return unsafe.Pointer(a | cPoison)
}

// c23VirtCheck is called by a virtual call of the object at this whose
// word holds w, a table's value with cVirtTag. It returns the value
// if it is of a class that the object is, having stored it in the word,
// and stops the program otherwise.
//
//go:linkname c23VirtCheck
func c23VirtCheck(this unsafe.Pointer, w uintptr) unsafe.Pointer {
	v := w &^ cVirtTag
	if !cVirtValue(w) || !cVirtIs(v&^cPoison) {
		throw("checkptr: virtual call of an object whose table is no class's")
	}
	if q := checkptrConvC(this, (*cVirtTable)(unsafe.Pointer(v&^cPoison)).elem, 1); q != this {
		throw("checkptr: virtual call of an object that is not of its table's class")
	}
	// (Not if the word was written meanwhile: that is asked about
	// by the next call.)
	atomic.Casuintptr((*uintptr)(unsafe.Pointer(uintptr(this)&^cPtrBits)), w, v)
	return unsafe.Pointer(v)
}

// c23VirtFail is called by a virtual call of an object whose table is
// not of a class that is derived from the call's.
//
//go:linkname c23VirtFail
func c23VirtFail() {
	throw("checkptr: virtual call of an object whose table is of a class that is not derived from the call's")
}

// cVirtTagWords puts cVirtTag on the tables that the words from lo to
// hi hold: they were copied there, or the object that they are in is
// being used for something else.
//
//go:nosplit
func cVirtTagWords(lo, hi uintptr) {
	vlo := cVirt.lo
	if vlo == 0 {
		return
	}
	const word = goarch.PtrSize
	for a := alignUp(lo, word); a+word <= hi; a += word {
		p := (*uintptr)(unsafe.Pointer(a))
		if v := *p; v-cPoison-vlo < cVirtSize && v&cVirtTag == 0 {
			// (A store that came between is the program's race:
			// what it stored is asked about, whichever stays.)
			atomic.Casuintptr(p, v, v|cVirtTag)
		}
	}
}
