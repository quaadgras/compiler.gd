// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"internal/abi"
	"internal/runtime/atomic"
	"unsafe"
)

// The virtual functions of a class of C++ are the methods of a Go type,
// and the word of an object that says which class it is of holds the
// table of an interface (an itab): a virtual call is a call of a method
// of the interface value that the table and the object are (c23.Virtual).
//
// An interface value of Go's is safe because nothing but the compiler
// writes its two words. An object's table is in memory that the program
// has: a copy of another object's bytes over it, or a pointer stored
// through a void **, would make the functions of one class run on an
// object of another. So the word is sealed: a bit of its shadow byte
// (cWordSealed) says that the table there is of a class that the object
// at the word is, as its words are claimed. A constructor sets it when
// it stores the table (c23VirtSeal), and a call that does not find it
// asks (c23VirtCheck), which sets it if the answer is yes. It is cleared
// by what could make it wrong: a store to the word that is not a
// constructor's (c23PtrStore, a copy), and the words of the object
// being claimed for something else (cRepair). Bytes stored over the
// word claim it again, which is the second.
//
// A word with no shadow byte (an object of Go's heap, a system without
// the shadow) is never sealed: every call of it asks.

// cWordSealed is the bit, in the byte of a word that is whole in its
// object (cWordIn): the bits of cWordPart mean nothing there.
const cWordSealed = 0x04

// c23VirtSeal is called by a constructor that stored its class's table
// in the word at p, the first of the object or of a base's part of it.
//
//go:linkname c23VirtSeal
//go:nosplit
func c23VirtSeal(p unsafe.Pointer) {
	if !cShadowOn {
		return
	}
	a := uintptr(p)
	if a < minLegalPointer || a&(cPoison|cEnd|7) != 0 {
		return
	}
	sp := cShadowOf(a &^ cPtrBits)
	if atomic.Load8(sp)&(cWordIn|3) == cWordIn|cTyped {
		atomic.Or8(sp, cWordSealed)
	}
}

// cVirtUnseal clears the seals of the words from lo to hi.
//
//go:nosplit
func cVirtUnseal(lo, hi uintptr) {
	if !cShadowOn {
		return
	}
	for a := lo &^ 7; a < hi; a += 8 {
		sp := cShadowOf(a)
		if b := atomic.Load8(sp); b&(cWordIn|cWordSealed) == cWordIn|cWordSealed {
			atomic.And8(sp, ^uint8(cWordSealed))
		}
	}
}

// c23VirtCheck is called before a virtual call of the object at this
// whose word is not sealed: tab is what the word holds, and inter the
// interface that the call is of. It returns if the call may be made,
// and seals the word if it has a byte.
//
//go:linkname c23VirtCheck
func c23VirtCheck(this, tab unsafe.Pointer, inter *_type) {
	it := cVirtItab(uintptr(tab))
	if it == nil {
		throw("checkptr: virtual call of an object whose table is no class's")
	}
	if !cVirtImplements(it.Inter, (*interfacetype)(unsafe.Pointer(inter))) {
		throw("checkptr: virtual call of an object whose table is of a class that is not derived from the call's")
	}
	if it.Type.Kind() != abi.Pointer {
		throw("checkptr: virtual call of an object whose table is no class's")
	}
	elem := (*ptrtype)(unsafe.Pointer(it.Type)).Elem
	if q := checkptrConvC(this, elem, 1); q != this {
		throw("checkptr: virtual call of an object that is not of its table's class")
	}
	c23VirtSeal(this)
}

// cVirtItab returns the table at a if it is one that the compiler made.
func cVirtItab(a uintptr) *itab {
	for md := &firstmoduledata; md != nil; md = md.next {
		p := md.types + md.itaboffset
		end := p + md.itabsize
		if a < p || a >= end {
			continue
		}
		for p < end {
			it := (*itab)(unsafe.Pointer(p))
			if p == a {
				return it
			}
			p += uintptr(it.Size())
		}
	}
	return nil
}

// cVirtImplements reports whether the methods of want are the first of
// have's, in order: the functions of a class's table begin with its
// base's.
func cVirtImplements(have, want *interfacetype) bool {
	if have == want {
		return true
	}
	if len(have.Methods) < len(want.Methods) {
		return false
	}
	ht, wt := toRType(&have.Type), toRType(&want.Type)
	for i := range want.Methods {
		h, w := &have.Methods[i], &want.Methods[i]
		if ht.nameOff(h.Name).Name() != wt.nameOff(w.Name).Name() || ht.typeOff(h.Typ) != wt.typeOff(w.Typ) {
			return false
		}
	}
	return true
}
