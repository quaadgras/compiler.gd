// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"internal/abi"
	"unsafe"
)

// The virtual functions of C++ (runtime/cvirt.go, doc/gd/cc.md). cmd/cc
// declares an interface for each class that has them, whose methods are
// the entries of the class's table by number, and for each table a type
// that has the functions for methods:
//
//	type vt_struct_Shape interface { V0000(*struct_Shape) Long; V0001() }
//	type vr_g__ZTV2Sq struct_Sq
//	func (this *vr_g__ZTV2Sq) V0000(o *struct_Shape) Long { return c__ZNK2Sq4areaEPK5Shape((*struct_Sq)(this), o) }
//	var g__ZTV2Sq = c23.NewTable(vt_struct_Sq((*vr_g__ZTV2Sq)(nil)), (*struct_Sq)(nil), c23.Class[vt_struct_Shape](), c23.Class[vt_struct_Sq]())
//
// A constructor stores the table with SetTable, and a virtual call is
// Virtual[vt_struct_Shape](unsafe.Pointer(p), 0).V0000(o).

// VTable is a table of virtual functions: what the word of an object
// that says its class says. The runtime makes them. A pointer to one
// that the program's memory holds is not its address: it has a bit
// that no address has (virtPoison), so that what the program reads
// from an object is nothing that it can load or store through.
type VTable struct {
	itab    unsafe.Pointer            // of the class's interface and the type that has the functions for methods
	elem    unsafe.Pointer            // the type of an object with the table
	n       uintptr                   // the classes in display
	display [virtDepth]unsafe.Pointer // the classes that the class is derived from, itself last: the types of their interfaces
}

// virtDepth is how many classes a table lists (runtime.cVirtDepth).
const virtDepth = 29

// virtTag is the bit of a table's address in an object's word that
// says that the table is to be checked against the object.
const virtTag = 1

// virtPoison is the bit of a table's address in memory that no address
// has (runtime.cPoison).
const virtPoison = (^uintptr(0) >> 63) << 55

// ifaceWords is an interface value.
type ifaceWords struct {
	tab    unsafe.Pointer
	data   unsafe.Pointer
	inline complex128
}

//go:linkname virtCheck runtime.c23VirtCheck
//go:noescape
func virtCheck(this unsafe.Pointer, w uintptr) uintptr

//go:linkname virtFail runtime.c23VirtFail
func virtFail()

//go:linkname virtRegister runtime.c23VirtRegister
func virtRegister(itab unsafe.Pointer, elem, vtable *abi.Type, chain []unsafe.Pointer) unsafe.Pointer

// Class is what a table lists a class as: the type of the interface I
// of its virtual functions.
func Class[I any]() unsafe.Pointer { return unsafe.Pointer(abi.TypeFor[I]()) }

// NewTable makes the table of the objects that are a T, whose virtual
// functions are the methods of i, a nil pointer of the type that has
// them as the interface of T's class. chain is the classes that the
// class is derived from, the first base first, and itself.
//
//go:nocheckptr
func NewTable[I, T any](i I, _ *T, chain ...unsafe.Pointer) *VTable {
	return (*VTable)(virtRegister((*ifaceWords)(unsafe.Pointer(&i)).tab, abi.TypeFor[T](), abi.TypeFor[VTable](), chain))
}

// SetTable is what a constructor does first: it stores tab, its class's
// table, in the word at p, the first of the object or of the part of
// it that is a base's.
//
//go:nocheckptr
func SetTable(p unsafe.Pointer, tab *VTable) {
	*(**VTable)(p) = tab
}

// Virtual is the object at this as the interface I of the virtual
// functions of the class that the call is of, which is derived from
// depth classes, one from the other: a call of a method of it is the
// virtual call.
//
//go:nocheckptr
func Virtual[I any](this unsafe.Pointer, depth int) I {
	v := *(*uintptr)(this)
	if v&virtTag != 0 {
		// Copied there, or the object was used for something
		// else: is the table of a class that the object is?
		v = virtCheck(this, v)
	}
	vt := (*VTable)(unsafe.Add(unsafe.Pointer(nil), v^virtPoison))
	// The table's class is the call's, or derived from it: the
	// entry that is called is then a function of the call's type.
	if depth >= virtDepth || vt.display[depth] != unsafe.Pointer(abi.TypeFor[I]()) {
		virtFail()
	}
	w := ifaceWords{tab: vt.itab, data: this}
	return *(*I)(unsafe.Pointer(&w))
}

// As is p as a pointer to a T, with no check: this, in a virtual
// function, which the table that the call found it in says is one.
//
//go:nocheckptr
func As[T any](p unsafe.Pointer) *T { return (*T)(p) }
