// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"internal/abi"
	"unsafe"
)

// A union of C's that has a pointer in a member is to Go its bytes and
// one pointer, a UnionRef (doc/gd/cc.md, "Unions"). The members that
// have no pointer are in the bytes. Whatever of it has a pointer, a
// member that is one or that has one inside it, or a value that C makes
// in its bytes through a cast, is in an object of the heap of its own, a
// union value (runtime/cunion.go), which the UnionRef points to. So a
// word of the union is never an integer to one member and a pointer to
// another; and a pointer that was taken to a member points to the
// object that the member was in then, which stays what it was when the
// union is used for something else and gets another.

// A UnionRef is the pointer of a union to its value: nil, or the
// address of a union value, which begins with a unionHeader.
type UnionRef unsafe.Pointer

// A unionHeader is what a union value begins with: runtime's cUnionHdr.
type unionHeader struct {
	typ  *abi.Type      // the type of the value that follows
	back unsafe.Pointer // the UnionRef of the union that this is the value of
}

// unionValue returns what the UnionRef at slot points to: a union's
// value, or anything else, or nil if it is a pointer that nothing is
// loaded through. What a union is copied from may not have been a union
// (bison's parsers copy a value of the stack whatever member it last
// was): the runtime looks what it is before it is used as one.
//
//go:nocheckptr
func unionValue(slot *UnionRef) *unionHeader {
	u := uintptr(*slot)
	if u&(endTag|poisonTag) != 0 || u < 4096 || unsafe.Sizeof(u) == 8 && uint64(u)>>48 != 0 {
		// (The last two are no address: what was in the memory when it
		// was used for something else.)
		return nil
	}
	return (*unionHeader)(*slot)
}

// UnionBox returns the value of type M of the union whose UnionRef is
// at slot: what it points to, if that is the union's own value of an M,
// and otherwise a new one that the union gets (runtime.c23UnionBox: a
// copy, if the value came in a copy of the union's bytes; the same
// pointer converted, if M and what the union held are pointers; zero
// otherwise).
//
//go:nocheckptr
func UnionBox[M any](slot *UnionRef) *M {
	t := abi.TypeFor[M]()
	if h := unionValue(slot); h != nil && h.typ == t && h.back == unsafe.Pointer(slot) {
		return (*M)(unsafe.Add(unsafe.Pointer(h), unsafe.Sizeof(unionHeader{})))
	}
	return (*M)(unionBox(slot, t))
}

// UnionSet is UnionBox for a member that is stored whole next: what the
// union held is not looked at, so a pointer that it had is not converted
// to what it never was to C. (The conversion claims the memory that it
// is to: a parser that stores a null in what held a list, which another
// of its values has now, would take the list from that one.)
//
//go:nocheckptr
func UnionSet[M any](slot *UnionRef) *M {
	t := abi.TypeFor[M]()
	if h := unionValue(slot); h != nil && h.typ == t && h.back == unsafe.Pointer(slot) {
		return (*M)(unsafe.Add(unsafe.Pointer(h), unsafe.Sizeof(unionHeader{})))
	}
	return (*M)(unionSet(slot, t))
}

//go:linkname unionSet runtime.c23UnionSet
func unionSet(slot *UnionRef, t *abi.Type) unsafe.Pointer

// UnionAddr stores the address that the pointer v is in the first bytes
// of the union at u, which has a member that is an integer of a
// pointer's size where v was stored in a member that is a pointer: C
// reads the address there, in the integer (a union that is null if its
// integer is 0, when it holds a pointer or the number of an object).
// The pointer itself is in the union's value.
//
//go:nocheckptr
func UnionAddr(u unsafe.Pointer, v unsafe.Pointer) {
	*(*uintptr)(u) = uintptr(v)
}

//go:linkname unionBox runtime.c23UnionBox
func unionBox(slot *UnionRef, t *abi.Type) unsafe.Pointer

// UnionClone is for a union that was copied whole, as part of a struct
// that was assigned: the copy, whose UnionRef is at slot, gets a value
// of its own now, as it would when it is next used.
//
//go:nocheckptr
func UnionClone(slot *UnionRef) {
	if h := unionValue(slot); h != nil && h.back != unsafe.Pointer(slot) {
		unionClone(slot)
	}
}

//go:linkname unionClone runtime.c23UnionClone
func unionClone(slot *UnionRef)

// UnionMove moves the union of n bytes at src to dst, a union of the same
// type (__cc_union_move): its bytes are copied, and its value is dst's
// from now on, which src no longer has. A copy would make dst a value of
// its own, which a move need not: Godot's Variant, whose move leaves its
// source empty.
//
//go:nocheckptr
func UnionMove(dst, src *Void, n ULong) {
	d, s := unsafe.Pointer(dst), unsafe.Pointer(src)
	ref := uintptr(n) - unsafe.Sizeof(UnionRef(nil))
	if d == s || uintptr(n) < unsafe.Sizeof(UnionRef(nil)) {
		return
	}
	copy(unsafe.Slice((*byte)(d), ref), unsafe.Slice((*byte)(s), ref))
	*(*UnionRef)(unsafe.Add(d, ref)) = *(*UnionRef)(unsafe.Add(s, ref))
	unionMove((*UnionRef)(unsafe.Add(d, ref)), (*UnionRef)(unsafe.Add(s, ref)))
}

// UnionMoveRef is for a union that cmd/cc copied whole from another
// (__cc_union_move): the value that the pointer at src held is the one at
// dst's from now on, not a copy for it, and src holds none.
func UnionMoveRef(dst, src *UnionRef) {
	if *src != nil {
		unionMove(dst, src)
	}
}

//go:linkname unionMove runtime.c23UnionMove
//go:noescape
func unionMove(dst, src *UnionRef)

//go:linkname unionPointer runtime.c23UnionPointer
func unionPointer(x unsafe.Pointer) (unsafe.Pointer, bool)

// UnionValuePtr returns the pointer that a union holds, of which p is
// the copy that was passed by value in variable arguments, if the
// union is one that is laid out as bytes and a UnionRef: the library's
// functions that take such a union (semctl's union semun, which the
// program declares) look there for its pointer members.
//
//go:nocheckptr
func UnionValuePtr(p *Void) (*Void, bool) {
	const word = unsafe.Sizeof(uintptr(0))
	n, ok := usable(unsafe.Pointer(p))
	if !ok || word != 8 || n < 2*word || n%word != 0 {
		return nil, false
	}
	ref := *(*unsafe.Pointer)(unsafe.Add(unsafe.Pointer(p), n-word))
	if ref == nil {
		return nil, true
	}
	q, ok := unionPointer(ref)
	return (*Void)(q), ok
}

// The unions of C's own headers that have a pointer in a member (union
// sigval, epoll_data_t, the handlers of a struct sigaction) are laid
// out as any other union is: the bytes of the members without a
// pointer, and a UnionRef after them. The library is given the address
// of one, and reads and writes it with these, as the code that cmd/cc
// generates does for the members: the integers in the bytes, with
// Load and Store, and the pointer in the union's value.

// UnionRefs says whether a union that has a pointer in a member is its
// bytes and a UnionRef: with 8-byte words (cmd/cc's unionPtr). With 4
// it is its words, and its pointer is where its integers are.
const UnionRefs = WordSize == 8

// loadRef and storeRef load and store the UnionRef at slot, which the
// caller checked to be in an object: the word is the union's, and is
// claimed for nothing else by these.
//
//go:nocheckptr
func loadRef(slot unsafe.Pointer) unsafe.Pointer { return *(*unsafe.Pointer)(slot) }

//go:nocheckptr
func storeRef(slot unsafe.Pointer, v unsafe.Pointer) { *(*unsafe.Pointer)(slot) = v }

// refAt is the UnionRef at slot. (A conversion that is checked would
// be one of C's to a type with a pointer, at the address of a union:
// the union's value, as that type.)
//
//go:nocheckptr
func refAt(slot unsafe.Pointer) *UnionRef { return (*UnionRef)(slot) }

// UnionPtr returns the pointer that the union at u holds, whose bytes
// are the first n of it: what C reads as a member of it that is a
// pointer. It is nil if the union holds no pointer: an integer that
// was stored in the union's bytes is not one.
func UnionPtr(u *Void, n int) *Void {
	if !UnionRefs {
		return LoadPtr(u)
	}
	ref := loadRef(in(Add(u, n), int(WordSize)))
	if ref == nil {
		return nil
	}
	q, _ := unionPointer(ref)
	return (*Void)(q)
}

// SetUnionPtr makes the union at u, whose bytes are the first n of it,
// hold the pointer v, as C does when it stores a member that is a
// pointer; if v is nil it holds none. The union's value points back to
// the union, so what u points into is an object of the heap.
func SetUnionPtr(u *Void, n int, v *Void) {
	if !UnionRefs {
		StorePtr(u, v)
		return
	}
	slot := in(Add(u, n), int(WordSize))
	if v == nil {
		storeRef(slot, nil)
		return
	}
	*UnionBox[*Void](refAt(slot)) = v
}

// A SigVal is a union sigval {int sival_int; void *sival_ptr;}, and an
// epoll_data_t: the integer that is in its bytes, and the pointer that
// it holds. C that stores one member and reads the other reads zero,
// here as in the union.
type SigVal struct {
	Int uint64
	Ptr *Void
}

// SigValSize is sizeof(union sigval).
const SigValSize = (1 + UnionRefs2) * WordSize

// UnionRefs2 is 1 if UnionRefs and 0 otherwise.
const UnionRefs2 = WordSize / 8

// LoadSigVal reads the union at p, whose bytes are a word.
func LoadSigVal(p *Void) SigVal {
	if !UnionRefs {
		return SigVal{Int: uint64(Load32(p)), Ptr: LoadPtr(p)}
	}
	return SigVal{Int: Load64(p), Ptr: UnionPtr(p, int(WordSize))}
}

// StoreSigVal stores v in the union at p, whose bytes are a word.
func StoreSigVal(p *Void, v SigVal) {
	if !UnionRefs {
		if v.Ptr != nil {
			StorePtr(p, v.Ptr)
		} else {
			Store32(p, uint32(v.Int))
		}
		return
	}
	Store64(p, v.Int)
	SetUnionPtr(p, int(WordSize), v.Ptr)
}

// NewSigVal allocates a union sigval that is v: what a function that
// takes one by value is given the pointer to.
func NewSigVal(v SigVal) *Void {
	p := Calloc(1, uint64(SigValSize))
	StoreSigVal(p, v)
	return p
}

//go:linkname setUnionRef runtime.c23SetUnionRef
func setUnionRef(t *abi.Type)

func init() { setUnionRef(abi.TypeFor[UnionRef]()) }

// UnionGlobal tells the runtime of a variable of the program's data, of
// type T, that has a union with pointers in it: a pointer with no type
// that is the address of that union is then known for what it is when C
// converts it to a pointer to a member (runtime.checkptrConvC), as one
// into the heap is from the heap's types. It returns true.
func UnionGlobal[T any](p *T) bool {
	unionGlobal(unsafe.Pointer(p), abi.TypeFor[T]())
	return true
}

// HasUnions tells the runtime that the program has a union with
// pointers: cmd/cc's code calls it for a file that declares one, and
// the library does, whose own headers have some (a sigval). The
// runtime looks for the union that a pointer may be the address of only
// then (runtime.checkptrConvC). It returns true.
//
//go:linkname HasUnions runtime.c23HasUnions
func HasUnions() bool

// HasUnionsCxx is HasUnions for a unit of C++, which puts an object where
// there was another by its address alone (placement new).
func HasUnionsCxx() bool {
	unionsCxx()
	return HasUnions()
}

//go:linkname unionsCxx runtime.c23UnionsCxx
func unionsCxx()

//go:linkname unionGlobal runtime.c23UnionGlobal
func unionGlobal(p unsafe.Pointer, t *abi.Type)

// ConvSoft is (*T)(p) for a p that C made by adding to a pointer to a
// struct, the address of what follows an object: converted without
// taking the memory from what it holds (runtime.c23ConvSoft). cmd/cc
// writes it for such a cast to a pointer to another struct with
// pointers.
//
//go:nocheckptr
func ConvSoft[T any](p unsafe.Pointer) *T {
	return (*T)(convSoft(p, abi.TypeFor[T]()))
}

// Soft marks the conversion of p to a pointer as ConvSoft's, for the
// compiler, which takes the call away: (*T)(Soft(p)) is ConvSoft[T](p), with
// what is compared in the compiled code for any other conversion compared
// there (cmd/compile's markSoft).
//
//go:noinline
func Soft(p unsafe.Pointer) unsafe.Pointer { return p }

// firmSlow reports whether p has the bit of a pointer that nothing is loaded
// through. The compiler has its own of it, a check that a loop may make once
// (cmd/compile's cloops).
//
//go:nocheckptr
func firmSlow(p unsafe.Pointer) bool {
	return unsafe.Sizeof(uintptr(0)) == 8 && uint64(uintptr(p))&(1<<54) != 0
}

// Firm is p, a pointer that ConvSoft made and that is to be used: if the
// memory there held something else when p was made (cEnd), it is claimed for
// a T now, as (*T)(p) would have claimed it then. cmd/cc writes it where a
// local variable that is stepped along an array is used.
//
//go:nocheckptr
func Firm[T any](p *T) *T {
	if firmSlow(unsafe.Pointer(p)) {
		return firm[T](uintptr(unsafe.Pointer(p)))
	}
	return p
}

// FirmTo is Firm for an access to the first n bytes of what p points to,
// which may be all that the program allocated of it.
//
//go:nocheckptr
func FirmTo[T any](p *T, n uintptr) *T {
	if firmSlow(unsafe.Pointer(p)) {
		return firmTo[T](uintptr(unsafe.Pointer(p)), n)
	}
	return p
}

//go:noinline
//go:nosplit
//go:nocheckptr
func firmTo[T any](p, n uintptr) *T {
	return (*T)(convTo(unsafe.Pointer(p), abi.TypeFor[T](), n))
}

//go:linkname convTo runtime.c23ConvTo
func convTo(p unsafe.Pointer, t *abi.Type, n uintptr) unsafe.Pointer

// firm is Firm's runtime call. It is given the address alone, and is
// nosplit, as byteViewEnd is and for its reasons: a variable whose address
// C takes is not one of the heap for it.
//
//go:noinline
//go:nosplit
//go:nocheckptr
func firm[T any](p uintptr) *T { return (*T)(convHard(unsafe.Pointer(p), abi.TypeFor[T]())) }

//go:linkname convSoft runtime.c23ConvSoft
func convSoft(p unsafe.Pointer, t *abi.Type) unsafe.Pointer

// ConvLoad is (*T)(p) for a cast of C++'s to a pointer to const T, a T
// with no pointers: a view that is loaded through and never stored
// through, which claims nothing (runtime.c23ConvLoad). The cast that
// takes the const off is ConvHard.
//
//go:nocheckptr
func ConvLoad[T any](p unsafe.Pointer) *T {
	return (*T)(convLoad(p, abi.TypeFor[T]()))
}

//go:linkname convLoad runtime.c23ConvLoad
func convLoad(p unsafe.Pointer, t *abi.Type) unsafe.Pointer

// ByteView is unsafe.Pointer(p) for a cast of p, a pointer to another
// type, to a pointer to bytes: if p is to a type that did not fit in
// what is left of its object (cEnd: zlib's crc32 has a pointer to words
// at the last byte), the bytes there may still be read, and the runtime
// takes the bit off if one fits (runtime.c23ConvHard). Else p as it is.
//
//go:nocheckptr
func ByteView(p unsafe.Pointer) unsafe.Pointer {
	if uint64(uintptr(p))&(1<<54) != 0 {
		return byteViewEnd(uintptr(p))
	}
	return p
}

// byteViewEnd is ByteView's runtime call, given the address only: a
// pointer that it took would make a variable of the caller's whose
// address is viewed (zlib's &endian) one of the heap, for this case that
// is rare. What it returns is p, as the caller's escape analysis has it
// from ByteView's other return. It is nosplit: the address, a stack
// variable's, would not move with the stack in its own prologue.
//
//go:noinline
//go:nosplit
//go:nocheckptr
func byteViewEnd(p uintptr) unsafe.Pointer {
	return convHard(unsafe.Pointer(p), abi.TypeFor[uint8]())
}

// ConvHard is (*T)(p) where p is a pointer to const T already: the
// memory is claimed for a T, as any conversion to a *T claims it
// (runtime.c23ConvHard).
//
//go:nocheckptr
func ConvHard[T any](p unsafe.Pointer) *T {
	return (*T)(convHard(p, abi.TypeFor[T]()))
}

//go:linkname convHard runtime.c23ConvHard
func convHard(p unsafe.Pointer, t *abi.Type) unsafe.Pointer
