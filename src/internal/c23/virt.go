// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"internal/abi"
	"unsafe"
)

// VTable is what the word of an object of C++'s that says its class
// points to: the table of an interface of Go's, whose methods the
// class's virtual functions are (runtime/cvirt.go). No type of C's is
// a pointer to it, so no pointer of C's is to the word as something
// that it may store there.
type VTable struct {
	_ [0]func()
	_ uintptr
}

// ifaceWords is an interface value.
type ifaceWords struct {
	tab, data unsafe.Pointer
	inline    complex128
}

//go:linkname virtSeal runtime.c23VirtSeal
func virtSeal(p unsafe.Pointer)

//go:linkname virtCheck runtime.c23VirtCheck
func virtCheck(this, tab unsafe.Pointer, inter *abi.Type)

// TableOf is the table of the interface value i: I is the interface of
// a class's virtual functions, and i a nil pointer to the class.
//
//go:nocheckptr
func TableOf[I any](i I) *VTable {
	return (*VTable)((*ifaceWords)(unsafe.Pointer(&i)).tab)
}

// SetTable is what a constructor does first: it stores tab, its class's
// table, in the word at p, the first of the object or of the part of
// it that is a base's.
//
//go:nocheckptr
func SetTable(p **VTable, tab *VTable) {
	*p = tab
	virtSeal(unsafe.Pointer(p))
}

// Virtual is the object at this, whose first word holds tab, as the
// interface I of the virtual functions of the class that the call is
// of: a call of a method of it is the virtual call.
//
//go:nocheckptr
func Virtual[I any](this unsafe.Pointer, tab *VTable) I {
	if *(*uint8)(unsafe.Pointer(uintptr(shadowBase) + uintptr(this)>>3))&(wordIn|wordSealed) != wordIn|wordSealed {
		virtCheck(this, unsafe.Pointer(tab), abi.TypeFor[I]())
	}
	w := ifaceWords{tab: unsafe.Pointer(tab), data: this}
	return *(*I)(unsafe.Pointer(&w))
}

// The shadow of C's memory (runtime/cshadow.go, cvirt.go).
const (
	shadowBase = 0x4000_0000_0000
	wordIn     = 0x80
	wordSealed = 0x04
)
