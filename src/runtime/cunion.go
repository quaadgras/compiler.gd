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

// The values of C's unions (doc/gd/cc.md, "Unions").
//
// A union of C's that has a pointer in a member is, where it is, its
// bytes, in which its members without pointers are, and one pointer.
// Whatever of it has a pointer is in an object of the heap of its own,
// a union value, which that pointer points to: so no word is an integer
// to one member and a pointer to another, and a pointer that was taken
// to a member is to an object that stays what it was when the union is
// used for something else and gets another value.
//
// A union value is an object of C's spans (cspan.go). It begins with a
// header of two words, what it is the value of:
//
//	typ  *_type          // the type of the value that follows
//	back unsafe.Pointer  // the pointer of the union that it is the value of
//
// and the value follows, its words claimed for what the type has there
// (cclaim.go), as malloc that is told the type claims them. The first
// word's claim says that the object is a union value (cUnionValueID).
// The back reference is how an access through a union knows that the
// value is its own, and not one that came in a copy of the union's
// bytes; and how a pointer to the value finds its union again.

// cUnionHeader is the size of the header of a union value.
const cUnionHeader = 2 * goarch.PtrSize

// cUnionValueID is the id of the claim of the first word of a union
// value, which holds its type: no type has it.
const cUnionValueID = ^uint32(0)

// cUnionHdr is the header of a union value.
type cUnionHdr struct {
	typ  *_type
	back unsafe.Pointer
}

// cUnionNew allocates a union value of typ, zero, for the union whose
// pointer is at back: size bytes, if that is more than typ has (the
// union's other bytes, which a value made of another member's keeps).
func cUnionNew(typ *_type, back unsafe.Pointer, size uintptr) unsafe.Pointer {
	const word = goarch.PtrSize
	x := mallocC(cUnionHeader + max(size, typ.Size_))
	if x == nil {
		throw("out of memory")
	}
	s := spanOfUnchecked(uintptr(x))
	b := s.cBitsOf()
	w := (uintptr(x) - s.base()) / word
	ids := s.cIDsOf()
	if ids == nil {
		ids = s.newCIDs()
	}
	atomic.Store(ids.word(w), cUnionValueID)
	cClassSet(b, w, 1, cTyped)
	cClassSet(b, w+1, 1, cUntyped)
	cClaimValues(s, b, w+cUnionHeader/word, typ, typ.Size_)
	h := (*cUnionHdr)(x)
	h.typ, h.back = typ, back
	publicationBarrier()
	return x
}

// cUnionValue returns the header of the union value that p points to
// the beginning of, or nil if it points to none.
func cUnionValue(p unsafe.Pointer) *cUnionHdr {
	return cUnionValueAt(uintptr(p))
}

// cUnionValueAt is cUnionValue for an address that may be of nothing,
// as the one a header's size before a pointer is: it is an integer
// until it is known to be a union value's. As a pointer it would be
// one that the collector marks an object for, when it looks at the
// frame, that is not there: in what is after the last object of the
// span before, a mark that no object has.
func cUnionValueAt(a uintptr) *cUnionHdr {
	s := cSpanOf(a)
	if s == nil {
		return nil
	}
	b, ids := s.cBitsOf(), s.cIDsOf()
	if b == nil || ids == nil {
		return nil
	}
	i := s.objIndex(a)
	if a != s.base()+i*s.elemsize || s.isFree(i) {
		return nil
	}
	w := (a - s.base()) / goarch.PtrSize
	if cClass(b, w) != cTyped || atomic.Load(ids.word(w)) != cUnionValueID {
		return nil
	}
	return (*cUnionHdr)(unsafe.Pointer(a))
}

// c23UnionBox returns the value of type typ of the union whose pointer
// is at slot: what the pointer points to, if that is the union's own
// value of that type, and otherwise a new value that the union gets:
//
//   - a copy of the one it has, if that is of typ and another union's:
//     it came in a copy of the union's bytes (memcpy, realloc);
//   - the pointer that it has, converted as a pointer of C's is, if it
//     has a pointer and typ is one;
//   - and otherwise zero.
//
// internal/c23's UnionBox makes the first comparison itself.
//
//go:linkname c23UnionBox
func c23UnionBox(slot *unsafe.Pointer, typ *_type) unsafe.Pointer {
	if !cUnionsUsed {
		cUnionsUsed = true
	}
	if v := uintptr(*slot); v&cEnd != 0 && v&cPoison == 0 && cUnionValueAt(v&^cPtrBits) != nil {
		// The union's value, in a word that was claimed for another
		// pointer meanwhile.
		*slot = unsafe.Pointer(v &^ cPtrBits)
	}
	old := cUnionValue(*slot)
	if old != nil && old.typ == typ && old.back == unsafe.Pointer(slot) {
		return add(unsafe.Pointer(old), cUnionHeader)
	}
	if typ == cUnionBytesType() {
		// A copy of a union whose value is bytes (c23UnionClone): its
		// own bytes, all of them.
		if old != nil && old.typ == typ {
			ov := add(unsafe.Pointer(old), cUnionHeader)
			c23UnionFromBytes(slot, add(ov, goarch.PtrSize), *(*uintptr)(ov))
		} else {
			c23UnionFromBytes(slot, nil, 0)
		}
		return add(*slot, cUnionHeader)
	}
	var od unsafe.Pointer
	var on uintptr
	if old != nil {
		od, on = cUnionData(old)
	}
	pointers := old != nil && old.typ != typ && cIsPointer(old.typ) && cIsPointer(typ)
	size := typ.Size_
	if old != nil && !pointers {
		size = max(size, on)
	}
	x := cUnionNew(typ, unsafe.Pointer(slot), size)
	v := add(x, cUnionHeader)
	if old == nil {
		cUnionBytesValue(v, slot, *slot, typ)
	}
	if old != nil {
		ov := add(unsafe.Pointer(old), cUnionHeader)
		switch {
		case !pointers:
			// The value of the same member, of another (a union
			// that was copied), or bytes that native code wrote
			// (c23UnionFromBytes): its bytes, all of them, with
			// what they were claimed for, as memcpy has them. A
			// member read after another that native code filled
			// (an XEvent's xany, then its xconfigure) is what the
			// bytes are.
			c23Memmove(v, od, on)
			if old.typ == cUnionBytesType() && typ.Pointers() {
				cUnionNativePtrs(uintptr(v), uintptr(od), min(on, typ.Size_))
			}
			cUnionClones(v, typ)
		case cIsPointer(old.typ) && cIsPointer(typ):
			if p := *(*unsafe.Pointer)(ov); p != nil {
				if typ.Kind() == abi.Pointer {
					if elem := (*ptrtype)(unsafe.Pointer(typ)).Elem; elem.Size_ != 0 {
						p = checkptrConvC1(p, elem, false, false)
					}
				}
				*(*unsafe.Pointer)(v) = p
			}
		}
	}
	cUnionSlot(slot, x)
	return v
}

// c23UnionSet is c23UnionBox for a value that is stored whole next
// (internal/c23's UnionSet): a new one, zero, whatever the union had.
//
//go:linkname c23UnionSet
func c23UnionSet(slot *unsafe.Pointer, typ *_type) unsafe.Pointer {
	if !cUnionsUsed {
		cUnionsUsed = true
	}
	x := cUnionNew(typ, unsafe.Pointer(slot), typ.Size_)
	cUnionSlot(slot, x)
	return add(x, cUnionHeader)
}

// cUnionSlot makes x the value of the union whose pointer is at slot.
func cUnionSlot(slot *unsafe.Pointer, x unsafe.Pointer) {
	// The word that points to the value is one that the collector
	// looks at from here on, if nothing said so yet: the library
	// gives a union of malloc's memory its value before C converts a
	// pointer to it.
	if s := cSpanOf(uintptr(unsafe.Pointer(slot))); s != nil {
		if b := s.cBitsOf(); b != nil {
			if w := (uintptr(unsafe.Pointer(slot)) - s.base()) / goarch.PtrSize; cClass(b, w) == cUnclaimed {
				cClassSet(b, w, 1, cUntyped)
			}
		}
	}
	*slot = x
}

// cUnionClones gives the unions inside of the value of type t at v, which
// was copied, values of their own: what is written in one of the copy's
// is not in the original's.
func cUnionClones(v unsafe.Pointer, t *_type) {
	if cUnionRefType == nil || !t.Pointers() {
		return
	}
	switch t.Kind() {
	case abi.Array:
		a := (*arraytype)(unsafe.Pointer(t))
		if k := a.Elem.Kind(); k != abi.Array && k != abi.Struct {
			return
		}
		for i := uintptr(0); i < a.Len; i++ {
			cUnionClones(add(v, i*a.Elem.Size_), a.Elem)
		}
	case abi.Struct:
		st := (*structtype)(unsafe.Pointer(t))
		for i := range st.Fields {
			f := &st.Fields[i]
			if f.Typ == cUnionRefType {
				c23UnionClone((*unsafe.Pointer)(add(v, f.Offset)))
			} else {
				cUnionClones(add(v, f.Offset), f.Typ)
			}
		}
	}
}

// cUnionNativePtrs is for the n bytes at d, the value of a member that
// a union got from its bytes at s, which native code wrote
// (c23UnionFromBytes): where the member has a pointer, the bytes are
// the pointer that native code put there, as they are in a struct that
// it fills, and not an integer that the program made a pointer of,
// which c23Memmove took them for. A pointer to native memory is kept as
// it is; one to what the program has is what its conversion to the
// member's type gives (cConvProbe).
func cUnionNativePtrs(d, s, n uintptr) {
	const word = goarch.PtrSize
	for off := uintptr(0); off+word <= n; off += word {
		dc, did := cWordOf(d + off)
		if dc < cUntyped || dc == cUnknown {
			continue
		}
		p := *(*uintptr)(unsafe.Pointer(s + off))
		if p < minLegalPointer || p&(cPoison|cEnd) != 0 {
			continue
		}
		nv := p
		if _, _, kind := cObjectOf(p); kind != cObjNone && dc == cTyped {
			if did >= cGoID {
				continue
			}
			nv = cConvProbe(p, did)
		}
		mp := acquirem()
		cShadeWord(p)
		*(*uintptr)(unsafe.Pointer(d + off)) = nv
		releasem(mp)
	}
}

// Native code (a library that dlopen loaded) knows a union as its bytes
// only: it reads what is in them and writes them (XNextEvent fills an
// XEvent), and knows nothing of the union's value. So a call of native
// code given a union has its value put in its bytes first
// (c23UnionToBytes), and after it, the union's value is its bytes
// (c23UnionFromBytes): a value of "bytes", which the next use of the
// union as a member copies (c23UnionBox).

// cUnionBytes is the type of a union value that is bytes: a header,
// then their number, then them.
type cUnionBytes struct{ n uintptr }

func cUnionBytesType() *_type {
	var v any = cUnionBytes{}
	return efaceOf(&v)._type
}

// c23UnionToBytes puts the value of the union whose pointer is at slot
// in its n bytes at b, if it has one.
//
//go:linkname c23UnionToBytes
func c23UnionToBytes(slot *unsafe.Pointer, b unsafe.Pointer, n uintptr) {
	h := cUnionValue(*slot)
	if h == nil || h.back != unsafe.Pointer(slot) {
		return
	}
	d, dn := cUnionData(h)
	c23Memmove(b, d, min(n, dn))
}

// c23UnionFromBytes makes the value of the union whose pointer is at
// slot its n bytes at b, as they are now.
//
//go:linkname c23UnionFromBytes
func c23UnionFromBytes(slot *unsafe.Pointer, b unsafe.Pointer, n uintptr) {
	if !cUnionsUsed {
		cUnionsUsed = true
	}
	const word = goarch.PtrSize
	x := mallocC(cUnionHeader + word + n)
	if x == nil {
		throw("out of memory")
	}
	s := spanOfUnchecked(uintptr(x))
	cb := s.cBitsOf()
	w := (uintptr(x) - s.base()) / word
	ids := s.cIDsOf()
	if ids == nil {
		ids = s.newCIDs()
	}
	atomic.Store(ids.word(w), cUnionValueID)
	cClassSet(cb, w, 1, cTyped)
	cClassSet(cb, w+1, 1, cUntyped)
	h := (*cUnionHdr)(x)
	h.typ, h.back = cUnionBytesType(), unsafe.Pointer(slot)
	v := add(x, cUnionHeader)
	*(*uintptr)(v) = n
	c23Memmove(add(v, word), b, n)
	publicationBarrier()
	*slot = x
}

// cUnionData returns where the value of the union value h is, and its
// size: all the bytes that it has.
func cUnionData(h *cUnionHdr) (unsafe.Pointer, uintptr) {
	v := add(unsafe.Pointer(h), cUnionHeader)
	if h.typ == cUnionBytesType() {
		return add(v, goarch.PtrSize), *(*uintptr)(v)
	}
	s := spanOfUnchecked(uintptr(unsafe.Pointer(h)))
	return v, s.cSizeOf(s.objIndex(uintptr(unsafe.Pointer(h)))) - cUnionHeader
}

// cIsPointer reports whether t is a pointer type.
func cIsPointer(t *_type) bool {
	return t.Kind() == abi.Pointer || t.Kind() == abi.UnsafePointer
}

// c23UnionClone is for a union that was copied whole, as part of a
// struct that was assigned: the copy, whose pointer is at slot, gets a
// value of its own now, as it would when it is next used.
//
//go:linkname c23UnionClone
func c23UnionClone(slot *unsafe.Pointer) {
	if old := cUnionValue(*slot); old != nil && old.back != unsafe.Pointer(slot) {
		c23UnionBox(slot, old.typ)
	}
}

// c23UnionMove is for the union whose pointer is at dst, a copy of the one
// whose pointer is at src (internal/c23's UnionMove): the value that they
// both point to is dst's from now on, and src has none. A value that src
// does not hold as its own (src was a copy too, which is made its own when
// it is used) is copied for dst, as c23UnionClone would.
//
//go:linkname c23UnionMove
func c23UnionMove(dst, src *unsafe.Pointer) {
	h := cUnionValue(*src)
	if h == nil || h.back != unsafe.Pointer(src) || *dst != *src {
		c23UnionClone(dst)
		return
	}
	h.back = unsafe.Pointer(dst)
	*src = nil
}

// c23UnionPointer returns the pointer that the union value at x holds,
// if it is the value of a pointer: for internal/c23's functions that are
// given a union by value.
//
//go:linkname c23UnionPointer
func c23UnionPointer(x unsafe.Pointer) (unsafe.Pointer, bool) {
	h := cUnionValue(x)
	if h == nil || !cIsPointer(h.typ) {
		return nil, false
	}
	return *(*unsafe.Pointer)(add(x, cUnionHeader)), true
}

// Where the unions are.
//
// A pointer with no type that C converts to a pointer to a type with
// pointers may be the address of a union, whose member of that type is
// not at that address but in the union's value. So the runtime knows
// where the unions are in what it has a type or claims for: in an
// object of Go's, from the object's type, in which a union is a struct
// whose last field is internal/c23's UnionRef; and in an object of C's
// from the claims of the union's first word and of its UnionRef, which
// have ids that no type has (cUnionStartID, cUnionRefID) and the number
// of words of the union's bytes. A union in a variable of the stack or
// in the program's data is not known here.

// cUnionRefType is internal/c23's UnionRef, the type of the pointer of
// a union to its value: nil in a program that has no C.
var cUnionRefType *_type

// c23SetUnionRef tells the runtime the type of a union's pointer.
//
//go:linkname c23SetUnionRef
func c23SetUnionRef(t *_type) { cUnionRefType = t }

// cUnionsUsed says that the program has a union with pointers: C that
// declares one says so as the program starts (c23HasUnions), and a
// conversion looks for the union that its pointer may be the address of
// only then.
var cUnionsUsed bool

// c23HasUnions is what the code that cmd/cc generates for a union with
// pointers calls as the program starts. It returns true.
//
//go:linkname c23HasUnions
func c23HasUnions() bool {
	cUnionsUsed = true
	return true
}

// cUnionsCxx says that a unit of C++ declares such a union (cUnionReused).
var cUnionsCxx bool

//go:linkname c23UnionsCxx
func c23UnionsCxx() { cUnionsCxx = true }

// cIntcapType is internal/c23's Intcap, an intptr_t or a uintptr_t of
// C's in memory: nil in a program that has no C. cCapID is the id of a
// word that is claimed for one.
var (
	cIntcapType *_type
	cCapID      uint32
)

// c23SetIntcap tells the runtime the type of an intptr_t in memory.
//
//go:linkname c23SetIntcap
func c23SetIntcap(t *_type) {
	cIntcapType = t
	_, cCapID = cWant(compatCap, t, 0, true)
}

// The ids of the claims of a union's first word, which is claimed for
// no pointer, and of its UnionRef, which is claimed for a pointer of a
// type: with the number of words of the union's bytes in the low bits.
const (
	cUnionStartID = 0x80000000
	cUnionRefID   = 0xC0000000
	cUnionWords   = 0x3FFFFFFF
)

// cUnionMirror reports whether t is what Go has for a union with
// pointers, and returns the number of bytes before its UnionRef.
func cUnionMirror(t *_type) (uintptr, bool) {
	if cUnionRefType == nil || t.Kind() != abi.Struct {
		return 0, false
	}
	st := (*structtype)(unsafe.Pointer(t))
	if n := len(st.Fields); n > 0 && st.Fields[n-1].Typ == cUnionRefType {
		return st.Fields[n-1].Offset, true
	}
	return 0, false
}

// What cUnionIn finds at an offset.
const (
	cUnionNone  = iota
	cUnionStart // the first of the bytes of a union that has bytes
	cUnionRef   // the UnionRef of a union
)

// cUnionIn reports whether a union begins, or has its UnionRef, at
// offset off of a value of type t, and returns the number of bytes
// before the UnionRef.
func cUnionIn(t *_type, off uintptr) (int, uintptr) {
	for {
		switch t.Kind() {
		case abi.Array:
			a := (*arraytype)(unsafe.Pointer(t))
			if a.Len == 0 || a.Elem.Size_ == 0 {
				return cUnionNone, 0
			}
			off %= a.Elem.Size_
			t = a.Elem
		case abi.Struct:
			if n, ok := cUnionMirror(t); ok {
				switch off {
				case n:
					return cUnionRef, n
				case 0:
					return cUnionStart, n
				}
				return cUnionNone, 0
			}
			st := (*structtype)(unsafe.Pointer(t))
			var f *abi.StructField
			for i := range st.Fields {
				if g := &st.Fields[i]; g.Typ.Size_ != 0 && g.Offset <= off && off < g.Offset+g.Typ.Size_ {
					f = g
					break
				}
			}
			if f == nil {
				return cUnionNone, 0
			}
			off -= f.Offset
			t = f.Typ
		default:
			return cUnionNone, 0
		}
	}
}

// cUnionID returns the id of the claim of the word at offset off of a
// value of type t, if a union begins or has its UnionRef there, and
// the class that goes with it; 0 otherwise.
func cUnionID(t *_type, off uintptr) (class, id uint32) {
	if cUnionRefType == nil {
		return 0, 0
	}
	switch k, n := cUnionIn(t, off); k {
	case cUnionStart:
		return cScalar, cUnionStartID | uint32(n/goarch.PtrSize)
	case cUnionRef:
		return cTyped, cUnionRefID | uint32(n/goarch.PtrSize)
	}
	return 0, 0
}

// cUnionAt returns the address of the UnionRef of the union that begins
// at a, or nil if no union is known to begin there.
func cUnionAt(a uintptr) *unsafe.Pointer {
	const word = goarch.PtrSize
	s := spanOfHeap(a)
	if s == nil {
		// A variable of the program's data that the runtime was
		// told of?
		if g, ok := cUnionGlobalAt(a); ok {
			switch k, n := cUnionIn(g.typ, a-g.base); {
			case k == cUnionStart:
				return (*unsafe.Pointer)(unsafe.Pointer(a + n))
			case k == cUnionRef && n == 0:
				return (*unsafe.Pointer)(unsafe.Pointer(a))
			}
		}
		return nil
	}
	if a%word != 0 || s.isUserArenaChunk {
		return nil
	}
	i := s.objIndex(a)
	if s.isFree(i) {
		return nil
	}
	if s.spanclass.c() {
		b, ids := s.cBitsOf(), s.cIDsOf()
		if b == nil || ids == nil {
			return nil
		}
		w := (a - s.base()) / word
		id := atomic.Load(ids.word(w))
		if id == cUnionValueID || id < cUnionStartID {
			return nil
		}
		n := uintptr(id & cUnionWords)
		if id >= cUnionRefID {
			if n != 0 || cClass(b, w) != cTyped {
				return nil
			}
			return (*unsafe.Pointer)(unsafe.Pointer(a))
		}
		// The first of its bytes: its UnionRef says the same.
		if cClass(b, w+n) != cTyped || atomic.Load(ids.word(w+n)) != cUnionRefID|uint32(n) {
			return nil
		}
		return (*unsafe.Pointer)(unsafe.Pointer(a + n*word))
	}
	base := s.base() + i*s.elemsize
	typ, tbase := checkptrObjectType(s, base)
	if typ == nil || a < tbase || typ.Size_ == 0 {
		return nil
	}
	switch k, n := cUnionIn(typ, (a-tbase)%typ.Size_); {
	case k == cUnionStart:
		return (*unsafe.Pointer)(unsafe.Pointer(a + n))
	case k == cUnionRef && n == 0:
		return (*unsafe.Pointer)(unsafe.Pointer(a))
	}
	return nil
}

// cViewOK reports whether a value of type v may be looked at where a
// value of type m is: checkptr_compat.go's rule, for every word of v.
func cViewOK(m, v *_type) bool {
	if m == v {
		return true
	}
	if v.Size_ > m.Size_ {
		return false
	}
	const word = goarch.PtrSize
	mmask, vmask := getGCMask(m), getGCMask(v)
	var seen compatSeen
	seen.c = true
	for w := uintptr(0); w < v.Size_; w += word {
		if !compatMaskBit(m, mmask, w) && !compatMaskBit(v, vmask, w) {
			continue
		}
		mk, mt, min := compatLeaf(m, w)
		vk, vt, vin := compatLeaf(v, w)
		if compatLeaves(mk, mt, min, vk, vt, vin, true, &seen) != compatOK {
			return false
		}
	}
	return true
}

// cUnionConv returns what the conversion of a to a pointer to elem
// gives, if that is not a itself.
func cUnionConv(a uintptr, elem *_type) unsafe.Pointer {
	if k, _ := cUnionIn(elem, 0); k != cUnionNone {
		// To a type that begins with a union: a's own, if a is one.
		// But a pointer to a union's value goes back to the union.
		// (If the value is not itself something that begins with a
		// union: then a is the address of that.)
		h := cUnionValueOf(a)
		if h != nil {
			if k, _ := cUnionIn(h.typ, 0); k != cUnionNone {
				h = nil
			}
		}
		if h != nil {
			if n, ok := cUnionMirror(elem); ok && *(*unsafe.Pointer)(h.back) == unsafe.Pointer(h) {
				if start := uintptr(h.back) - n; cUnionAt(start) == (*unsafe.Pointer)(h.back) {
					return unsafe.Pointer(start)
				}
			}
		}
		return nil
	}
	if ref := cUnionAt(a); ref != nil {
		if cUnionReused(a, uintptr(unsafe.Pointer(ref)), elem) {
			cUnionUnbox(a, ref, elem)
			return nil
		}
		return c23UnionBox(ref, elem)
	}
	if h := cUnionValueOf(a); h != nil && !cViewOK(h.typ, elem) && *(*unsafe.Pointer)(h.back) == unsafe.Pointer(h) {
		if start, ok := cUnionStartOf(uintptr(h.back)); ok && cUnionReused(start, uintptr(h.back), elem) {
			// The address of the union, that the program had as
			// one of its value.
			cClaimAt(start, elem)
			return unsafe.Pointer(start)
		}
		return c23UnionBox((*unsafe.Pointer)(h.back), elem)
	}
	return nil
}

// cUnionReused reports whether a conversion of a, where a union begins whose
// UnionRef is at ref, to a pointer to elem is of the memory that the union
// is in and not of the union: it is what malloc gave, and an elem is more
// than the union's bytes, so it is none of its members. An allocator of the
// program's own gave the memory again, for something else.
//
// What is no more than the union may be either, a node of a list of free
// memory (or an array of pointers), or a member that the program reaches by
// the union's address, as a void *. (A cast of the union's address itself
// is cmd/cc's unionCast.) In C it is taken for the first, and the union's
// value is put in its bytes if it is an elem, where the program finds it
// if it is the second (cUnionUnbox, cUnionBytesValue). C++ builds a member
// where the union is with a new expression that is given such a void *,
// and it is taken for the second.
func cUnionReused(a, ref uintptr, elem *_type) bool {
	if elem.Size_ <= max(ref-a, goarch.PtrSize) {
		if cUnionsCxx {
			return false
		}
	} else {
		if a == ref && cUnionsCxx {
			return false
		}
		if h := cUnionValue(*(*unsafe.Pointer)(unsafe.Pointer(ref))); h != nil && h.back == unsafe.Pointer(ref) && h.typ == elem {
			return false // more than its bytes, which it is not in
		}
	}
	s := spanOfHeap(a)
	if s == nil || s.isUserArenaChunk || !s.spanclass.c() {
		return false
	}
	i := s.objIndex(a)
	return elem.Size_ <= s.base()+i*s.elemsize+s.cSizeOf(i)-a && a&(uintptr(min(elem.Align_, goarch.PtrSize))-1) == 0
}

// cUnionUnbox puts the value of the union that begins at a, whose UnionRef
// is at ref, where the union is, if it is of the type elem and not more than
// the union's bytes: the memory is used as an elem from here on.
func cUnionUnbox(a uintptr, ref *unsafe.Pointer, elem *_type) {
	h := cUnionValue(*ref)
	if h == nil || h.typ != elem || h.back != unsafe.Pointer(ref) || elem.Size_ > max(uintptr(unsafe.Pointer(ref))-a, goarch.PtrSize) {
		return
	}
	*ref = nil
	cClaimAt(a, elem)
	c23Memmove(unsafe.Pointer(a), add(unsafe.Pointer(h), cUnionHeader), elem.Size_)
}

// cUnionBytesValue puts in v, the new value of type typ of the union whose
// UnionRef is at slot and which had none, the pointers that are where the
// union is, if there are any: what the program stored there through a
// pointer that did not say that it is to a union (cUnionReused).
func cUnionBytesValue(v unsafe.Pointer, slot *unsafe.Pointer, was unsafe.Pointer, typ *_type) {
	const word = goarch.PtrSize
	if cUnionsCxx || !typ.Pointers() {
		return
	}
	start, ok := cUnionStartOf(uintptr(unsafe.Pointer(slot)))
	if !ok || typ.Size_ > uintptr(unsafe.Pointer(slot))-start+word {
		return
	}
	mask := getGCMask(typ)
	for off := uintptr(0); off < typ.PtrBytes; off += word {
		if !compatMaskBit(typ, mask, off) {
			continue
		}
		a := start + off
		p := uintptr(was)
		if a != uintptr(unsafe.Pointer(slot)) {
			p = *(*uintptr)(unsafe.Pointer(a))
			if c, _ := cWordOf(a); c < cUntyped && !cCopiedHas(a, p) {
				return
			}
		}
		if p < minLegalPointer || p&cPoison != 0 {
			return
		}
		k, leaf, _ := compatLeaf(typ, off)
		if k == compatPtr && !compatBytePtr(leaf) {
			p = cConvProbeElem(p&^cPtrBits, (*ptrtype)(unsafe.Pointer(leaf)).Elem, true)
		} else if k != compatPtr && k != compatUnsafe {
			return
		}
		*(*unsafe.Pointer)(add(v, off)) = unsafe.Pointer(p)
	}
	for off := uintptr(0); off < typ.Size_; off += word {
		if off >= typ.PtrBytes || !compatMaskBit(typ, mask, off) {
			*(*uintptr)(add(v, off)) = *(*uintptr)(unsafe.Pointer(start + off))
		}
	}
}

// cUnionRefAt reports whether the word at a, of malloc's memory, is claimed
// for a UnionRef.
func cUnionRefAt(a uintptr) bool {
	s := spanOfHeap(a)
	if s == nil || a%goarch.PtrSize != 0 || s.isUserArenaChunk || !s.spanclass.c() {
		return false
	}
	b, ids := s.cBitsOf(), s.cIDsOf()
	if b == nil || ids == nil {
		return false
	}
	w := (a - s.base()) / goarch.PtrSize
	return cClass(b, w) == cTyped && atomic.Load(ids.word(w)) >= cUnionRefID
}

// cUnionStartOf returns where the union begins whose UnionRef is at ref, in
// memory of malloc's.
func cUnionStartOf(ref uintptr) (uintptr, bool) {
	s := spanOfHeap(ref)
	if s == nil || s.isUserArenaChunk || !s.spanclass.c() {
		return 0, false
	}
	b, ids := s.cBitsOf(), s.cIDsOf()
	if b == nil || ids == nil {
		return 0, false
	}
	w := (ref - s.base()) / goarch.PtrSize
	id := atomic.Load(ids.word(w))
	if cClass(b, w) != cTyped || id < cUnionRefID {
		return 0, false
	}
	start := ref - uintptr(id&cUnionWords)*goarch.PtrSize
	return start, cUnionAt(start) == (*unsafe.Pointer)(unsafe.Pointer(ref))
}

// cClaimAt claims the memory of malloc's at a for an elem.
func cClaimAt(a uintptr, elem *_type) {
	s := spanOfHeap(a)
	cClaim(s, s.objIndex(a), a, elem, 1, false, true)
}

// cUnionValueOf returns the header of the union value whose value
// begins at a, or nil.
func cUnionValueOf(a uintptr) *cUnionHdr {
	if a < cUnionHeader {
		return nil
	}
	return cUnionValueAt(a - cUnionHeader)
}

// A cUnionGlobal is a variable of the program's data that has a union
// with pointers in it.
type cUnionGlobal struct {
	base uintptr
	typ  *_type
}

// cUnionGlobals is the list of them, in blocks outside the heap: one is
// written and then counted, so a reader needs no lock.
var cUnionGlobals struct {
	lock   mutex
	n      atomic.Uintptr
	blocks [64]*[cUnionGlobalBlock]cUnionGlobal
	// The addresses that they are between, [lo, hi), set before n
	// counts the one that widens them: an address of the stack or
	// the heap, outside them, is not looked for in the list.
	lo, hi atomic.Uintptr
	// The first of them, sorted by address (cUnionGlobalSort): the
	// ones counted after it are looked at one by one.
	sorted atomic.Pointer[cUnionGlobalIndex]
}

// A cUnionGlobalIndex is the first n of cUnionGlobals, by address, in
// memory outside the heap.
type cUnionGlobalIndex struct {
	n uintptr
	e *cUnionGlobal // n of them
}

// cUnionGlobalTail is how many may be counted after the index before a
// lookup sorts them all again.
const cUnionGlobalTail = 64

const cUnionGlobalBlock = 256

// c23UnionGlobal tells the runtime of a variable at p, of type typ,
// that has a union with pointers in it: cmd/cc's code calls it for each
// as the program starts.
//
//go:linkname c23UnionGlobal
func c23UnionGlobal(p unsafe.Pointer, typ *_type) {
	g := &cUnionGlobals
	lock(&g.lock)
	n := g.n.Load()
	if n/cUnionGlobalBlock < uintptr(len(g.blocks)) {
		b := g.blocks[n/cUnionGlobalBlock]
		if b == nil {
			b = (*[cUnionGlobalBlock]cUnionGlobal)(persistentalloc(unsafe.Sizeof(*b), 0, &memstats.other_sys))
			g.blocks[n/cUnionGlobalBlock] = b
		}
		b[n%cUnionGlobalBlock] = cUnionGlobal{uintptr(p), typ}
		if lo := g.lo.Load(); lo == 0 || uintptr(p) < lo {
			g.lo.Store(uintptr(p))
		}
		if end := uintptr(p) + typ.Size_; end > g.hi.Load() {
			g.hi.Store(end)
		}
		g.n.Store(n + 1)
	}
	unlock(&g.lock)
}

// cUnionGlobalAt returns the variable that a is in, if the runtime was
// told of it.
func cUnionGlobalAt(a uintptr) (cUnionGlobal, bool) {
	g := &cUnionGlobals
	n := g.n.Load()
	if a < g.lo.Load() || a >= g.hi.Load() {
		return cUnionGlobal{}, false
	}
	ix := g.sorted.Load()
	if ix == nil || n-ix.n > cUnionGlobalTail {
		ix = cUnionGlobalSort()
	}
	// The last that begins at or before a, of the sorted ones: the
	// variables do not overlap.
	lo, hi := uintptr(0), ix.n
	for lo < hi {
		m := (lo + hi) / 2
		if cUnionGlobalOf(ix, m).base <= a {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo > 0 {
		if v := cUnionGlobalOf(ix, lo-1); a-v.base < v.typ.Size_ {
			return v, true
		}
	}
	for i := ix.n; i < n; i++ {
		if v := g.blocks[i/cUnionGlobalBlock][i%cUnionGlobalBlock]; a-v.base < v.typ.Size_ {
			return v, true
		}
	}
	return cUnionGlobal{}, false
}

func cUnionGlobalOf(ix *cUnionGlobalIndex, i uintptr) cUnionGlobal {
	return *(*cUnionGlobal)(add(unsafe.Pointer(ix.e), i*unsafe.Sizeof(cUnionGlobal{})))
}

// cUnionGlobalSort sorts the ones counted so far, if the index has not
// had them yet, and returns the index. The program's globals are told
// of as it starts, so it is made again a few times at most; the old
// ones are left (persistentalloc).
func cUnionGlobalSort() *cUnionGlobalIndex {
	g := &cUnionGlobals
	lock(&g.lock)
	n := g.n.Load()
	ix := g.sorted.Load()
	if ix == nil || ix.n != n {
		ix = (*cUnionGlobalIndex)(persistentalloc(unsafe.Sizeof(cUnionGlobalIndex{}), 0, &memstats.other_sys))
		ix.n = n
		if n > 0 {
			ix.e = (*cUnionGlobal)(persistentalloc(n*unsafe.Sizeof(cUnionGlobal{}), 0, &memstats.other_sys))
		}
		for i := uintptr(0); i < n; i++ {
			// Inserted in order: a few thousand at most.
			v := g.blocks[i/cUnionGlobalBlock][i%cUnionGlobalBlock]
			j := i
			for ; j > 0 && cUnionGlobalOf(ix, j-1).base > v.base; j-- {
				*(*cUnionGlobal)(add(unsafe.Pointer(ix.e), j*unsafe.Sizeof(v))) = cUnionGlobalOf(ix, j-1)
			}
			*(*cUnionGlobal)(add(unsafe.Pointer(ix.e), j*unsafe.Sizeof(v))) = v
		}
		g.sorted.Store(ix)
	}
	unlock(&g.lock)
	return ix
}

// c23ObjectType returns the type of the object of Go's that p points
// into, and where the value of that type that p is in begins: a
// variable of the stack or the data, or an object of the heap, which
// records its type. Or nil, for memory that has none (what malloc gave,
// native code's). For internal/c23, which finds the unions in what
// native code is given (unionArg).
//
//go:linkname c23ObjectType
func c23ObjectType(p unsafe.Pointer) (*_type, uintptr) {
	a := uintptr(p) &^ cPtrBits
	if a < minLegalPointer {
		return nil, 0
	}
	if base, _, typ, typed, state := checkptrVar(a); state == varFound {
		if typed && typ != nil {
			return typ, base
		}
		return nil, 0
	}
	if s := spanOfHeap(a); s != nil && !s.isUserArenaChunk && !s.spanclass.c() {
		base := s.base() + s.objIndex(a)*s.elemsize
		typ, tbase := checkptrObjectType(s, base)
		if typ == nil || a < tbase || typ.Size_ == 0 {
			return nil, 0
		}
		return typ, tbase + (a-tbase)/typ.Size_*typ.Size_
	}
	return nil, 0
}
