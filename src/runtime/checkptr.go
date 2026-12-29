// Copyright 2019 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"internal/abi"
	"internal/goarch"
	"internal/runtime/atomic"
	"internal/runtime/gc"
	"unsafe"
)

func checkptrAlignment(p unsafe.Pointer, elem *_type, n uintptr) {
	checkptrAlign(p, elem, n, false, false)
}

// checkptrAlignmentLoad is checkptrAlignment for a conversion whose
// result the compiler knows to be loaded through and nothing else, as
// in *(*uintptr)(p): what is not stored through may have integers where
// the memory has pointers (checkptr_compat.go).
func checkptrAlignmentLoad(p unsafe.Pointer, elem *_type, n uintptr) {
	checkptrAlign(p, elem, n, true, false)
}

// checkptrAlign is checkptrAlignment: elem is compared with what the
// memory is (checkptr_compat.go), and if p is to an object of C's
// (cspan.go), its words are claimed for what elem has there (cclaim.go).
// If c is set the conversion is one of a package of C's.
func checkptrAlign(p unsafe.Pointer, elem *_type, n uintptr, load, c bool) {
	// nil pointer is always suitably aligned (#47430).
	if p == nil {
		return
	}

	// Check that (*[n]elem)(p) is appropriately aligned.
	// Note that we allow unaligned pointers if the types they point to contain
	// no pointers themselves. See issue 37298.
	// TODO(mdempsky): What about fieldAlign?
	// (gd: pointers need no more than their own alignment; a string,
	// aligned to 16 with 8-byte words for a 16-byte access, is only
	// aligned to 8 in a stack frame: doc/gd/sso-string.md.)
	if elem.Pointers() && uintptr(p)&(uintptr(min(elem.Align_, goarch.PtrSize))-1) != 0 {
		if checkptrStop("checkptr: misaligned pointer conversion") {
			return
		}
	}

	// gd: these checks are on in every build (doc/gd/unsafe.md), so the
	// usual cases are found without looking for the allocation of
	// each end: a variable of the goroutine's stack, and one object of
	// the heap.
	size := n * elem.Size_
	if gp := getg(); gp.stack.lo <= uintptr(p) && uintptr(p) < gp.stack.hi {
		if !checkptrAlignVar(p, elem, size, load, c) && (uintptr(p)+size > gp.stack.hi || uintptr(p)+size < uintptr(p)) {
			// In no variable that is known, and not in the
			// stack whole.
			throw("checkptr: converted pointer straddles multiple allocations")
		}
		return
	}
	if s := spanOfHeap(uintptr(p)); s != nil && !s.isUserArenaChunk {
		base := s.base() + s.objIndex(uintptr(p))*s.elemsize
		if end := uintptr(p) + size; end > base+s.elemsize || end < uintptr(p) {
			if checkptrStop("checkptr: converted pointer straddles multiple allocations") {
				return
			}
		}
		typ, tbase := checkptrObjectType(s, base)
		if typ == elem && size != 0 && uintptr(p) >= tbase && (uintptr(p)-tbase)%elem.Size_ == 0 {
			// A pointer to what the object was allocated as.
			return
		}
		if s.spanclass.c() {
			// An object of C's has no type: its words are what
			// they were claimed for (cclaim.go).
			cClaim(s, s.objIndex(uintptr(p)), uintptr(p), elem, n, load, c)
			return
		}
		if typ != nil {
			// What the two checks say is of the types and of where in
			// the object the pointer is, and of nothing that is in the
			// memory: a conversion that passed passes again.
			k := checkptrPassedKey{uintptr(unsafe.Pointer(typ)), uintptr(unsafe.Pointer(elem)), uintptr(p) - tbase, size, base + s.elemsize - tbase, 0}
			if load {
				k.flags |= 1
			}
			if c {
				k.flags |= 2
			}
			if checkptrPassed(&k) {
				return
			}
			checkptrWhole(typ, tbase, base+s.elemsize, uintptr(p), elem, size)
			checkptrCompat(typ, tbase, base+s.elemsize, uintptr(p), elem, size, load, c)
			checkptrPass(&k)
			return
		}
		if wholeBitsEnabled {
			checkptrWholeSmall(s, base, uintptr(p), elem, size)
		}
		if s.spanclass.noscan() || heapBitsInSpan(s.elemsize) {
			checkptrPointers(s, uintptr(p), elem, n, load)
		}
		return
	}

	// A variable of the program's data.
	if checkptrAlignVar(p, elem, size, load, c) {
		return
	}

	// Not in the heap, and neither is its end: memory that is not Go's,
	// which has no bounds here.
	if size > 0 && uintptr(p)+size-1 >= uintptr(p) && spanOfHeap(uintptr(p)+size-1) == nil {
		return
	}

	// Check that (*[n]elem)(p) doesn't straddle multiple heap objects.
	// TODO(mdempsky): Fix #46938 so we don't need to worry about overflow here.
	if checkptrStraddles(p, size) {
		throw("checkptr: converted pointer straddles multiple allocations")
	}
}

// A checkptrPassedKey is all that the checks of a conversion of a
// pointer into an object of the heap that has a type depend on
// (checkptrWhole, checkptrCompat): the object's type and the type
// converted to, where in the object's values the pointer is, how many
// bytes the conversion is of, how far the object goes, and whether the
// conversion is only loaded through and is C's.
type checkptrPassedKey struct {
	typ, elem      uintptr
	lo, size, room uintptr
	flags          uintptr
}

// checkptrPassedN is how many conversions that passed a P remembers. A
// program converts the same few pointers again and again (the nodes of a
// sync.Map, each time it is read), and the comparison of two types word
// by word is hundreds of times what the conversion is.
//
// With 64, two conversions that a loop of Godot's makes in turn hashed to
// the same entry in some runs (which depends on where the linker puts
// their types), put each other out each time and made it 10% slower.
const checkptrPassedN = 256

func (k *checkptrPassedKey) slot() uintptr {
	h := (k.typ>>4)*0x9e3779b97f4a7c15 ^ (k.elem>>4)*0xc2b2ae3d27d4eb4f ^ (k.lo>>3)*0x165667b19e3779f9 ^ k.size
	return h >> (goarch.PtrSize*8 - 8)
}

// checkptrPassed reports whether the conversion that k is has passed its
// checks before, as far as the P remembers.
//
//go:nosplit
func checkptrPassed(k *checkptrPassedKey) bool {
	mp := acquirem()
	ok := false
	if pp := mp.p.ptr(); pp != nil {
		e := &pp.checkptrPassed[k.slot()]
		ok = e.typ == k.typ && e.elem == k.elem && e.lo == k.lo && e.size == k.size && e.room == k.room && e.flags == k.flags
	}
	releasem(mp)
	return ok
}

// checkptrPass records that the conversion that k is passed its checks:
// they returned. Types that are not of the program's own module (those
// that reflect makes) are not recorded, and neither is a conversion that
// was only asked about, which returns if it fails too.
//
//go:nosplit
func checkptrPass(k *checkptrPassedKey) {
	md := &firstmoduledata
	if k.typ < md.types || k.typ >= md.etypes || k.elem < md.types || k.elem >= md.etypes {
		return
	}
	mp := acquirem()
	if pp := mp.p.ptr(); pp != nil && !mp.cprobe {
		pp.checkptrPassed[k.slot()] = *k
	}
	releasem(mp)
}

// checkptrStop stops the program for a conversion that msg says what is
// wrong with, unless the conversion is only asked about (cConvProbe):
// then it reports true, and the conversion is to do nothing more.
func checkptrStop(msg string) bool {
	if mp := getg().m; mp.cprobe {
		mp.cprobeFail = true
		return true
	}
	throw(msg)
	return true
}

// What an address is in, for the checks of a package of C's.
const (
	cObjNone  = iota // nothing that the runtime knows the bounds of
	cObjC            // an object of C's: what malloc gave (cspan.go)
	cObjGo           // an object of Go's heap
	cObjStack        // the goroutine's stack
	cObjData         // the program's data
)

// cObjectOf returns what the address a is in, for the checks of a
// package of C's: where it begins and its size, which for an object of
// C's is what was asked for.
//
// It does not grow the stack: a is an address, of the stack too, which
// a stack that was copied while it was looked up would no longer have
// (its callers hold a as a uintptr, which the copy does not move).
//
//go:nosplit
func cObjectOf(a uintptr) (base, size uintptr, kind int) {
	if gp := getg(); gp.stack.lo <= a && a < gp.stack.hi {
		// A variable of a frame (stackvar.go). What is in none
		// that is known is that address and nothing more.
		if base, size, ok := cShadowStackVar(a); ok {
			return base, size, cObjStack
		}
		if base, size, _, _, state := checkptrVar(a); state == varFound {
			return base, size, cObjStack
		}
		return a, 0, cObjStack
	}
	if s := spanOfHeap(a); s != nil && !s.isUserArenaChunk {
		i := s.objIndex(a)
		base = s.base() + i*s.elemsize
		if s.spanclass.c() {
			return base, s.cSizeOf(i), cObjC
		}
		return base, s.elemsize, cObjGo
	}
	// (checkptrVar keeps the last few that it found.)
	switch base, size, _, _, state := checkptrVar(a); state {
	case varFound:
		return base, size, cObjData
	case varUnknown:
		return a, 0, cObjData
	}
	return 0, 0, cObjNone
}

// checkptrAlignVar is the check of the conversion of p to a pointer to
// size bytes of values of elem, if p is in a variable of the stack or of
// the program's data that is known (stackvar.go), and reports whether it
// is: the values are in the variable, and elem is compatible with the
// variable's type (checkptr_compat.go), as it is to be with the type of
// an object of the heap. A variable that has no type is bytes: it has
// no pointer. If c is set the conversion is one of a package of C's.
func checkptrAlignVar(p unsafe.Pointer, elem *_type, size uintptr, load, c bool) bool {
	base, vsize, typ, typed, state := checkptrVarAt(p)
	if state != varFound {
		return false
	}
	// (base is of the stack as it was: only where p is from it is
	// used, which is the same wherever the stack is.)
	checkptrConvVar(uintptr(p)-base, vsize, typ, typed, elem, size, load, c)
	return true
}

// checkptrConvVar is the check of a conversion to a pointer to size
// bytes of values of elem, at offset off of a variable of vsize bytes
// whose type is typ, if typed is set. If c is set the conversion is one
// of a package of C's, where bytes may be over anything.
func checkptrConvVar(off, vsize uintptr, typ *_type, typed bool, elem *_type, size uintptr, load, c bool) {
	if size > vsize-off {
		if checkptrStop("checkptr: converted pointer straddles multiple allocations") {
			return
		}
	}
	if size == 0 || !typed {
		return
	}
	if typ == nil || !typ.Pointers() {
		if elem.Pointers() {
			checkptrIncompatible(compatPtrInt, elem, typ, off)
		}
		return
	}
	if typ == elem && (off == 0 || off%elem.Size_ == 0) {
		// A pointer to what the variable is.
		return
	}
	if c && !elem.Pointers() && elem.Align_ == 1 {
		// Bytes, which C looks at everything as: what is stored
		// through them is looked at where it is stored.
		return
	}
	checkptrWhole(typ, 0, vsize, off, elem, size)
	checkptrCompatMem(typ, 0, vsize, off, elem, size, load, c, c)
}

// checkptrArithmeticC is checkptrArithmetic for a package that is C
// translated by cmd/cc, and returns the pointer that the arithmetic
// gives: p, which the compiled code made of the originals with cEnd
// taken off, or p with cEnd if it is to the end of the object.
//
// C's rule is the one that is checked: the result is in the object that
// an original is in, or one past its last byte. A pointer to the end is
// one that C makes all the time, the end of an array that a loop runs
// to; it has cEnd, so that a load or a store through it faults, and so
// has every pointer to that address, which is what lets one be compared
// with another. An object of C's on the heap has a byte after it
// (cPad), so that pointer is into the object's own memory to the
// collector; the end of anything else is where the next thing begins
// (cEndAddr).
//
// What is in nothing that the runtime knows the bounds of, memory that
// the program mapped, is let be for now.
func checkptrArithmeticC(p unsafe.Pointer, originals []unsafe.Pointer) unsafe.Pointer {
	// The addresses are looked up as integers, by functions that may
	// grow the stack: if it was copied meanwhile, an address of the
	// stack that was taken before is of the old one, and so is what
	// was made of it. The pointers themselves were adjusted, so the
	// check is made again with them (as in checkptrArithmeticC1,
	// checkptrConvC1 and checkptrAlignmentC).
	for {
		gp := getg()
		moves := gp.stackMoves
		r := checkptrArithmeticCMoved(p, originals)
		if gp.stackMoves == moves {
			return r
		}
	}
}

func checkptrArithmeticCMoved(p unsafe.Pointer, originals []unsafe.Pointer) unsafe.Pointer {
	r := uintptr(p)
	if len(originals) == 1 {
		if back := cBeforeOf(uintptr(originals[0])); back != nil {
			return cBeforeStep(r&^(cPoison|cPtrBits), back)
		}
	}
	if r&cPoison != 0 {
		// Made of what was no pointer: it stays that.
		return p
	}
	a := r &^ cEnd
	if a < minLegalPointer || a >= ^uintptr(0)-minLegalPointer {
		// An integer that C keeps in a pointer, or one added to
		// a null pointer: the address of nothing.
		return unsafe.Pointer(a)
	}
	known := false
	for _, original := range originals {
		o := uintptr(original)
		if o&cPoison != 0 || o >= minLegalPointer && cNoAddress(o) {
			// (The second is what was in a word before it was
			// claimed for a pointer, cClaimWord.)
			return unsafe.Pointer(a | cPoison)
		}
		base, size, kind := cObjectOf(cEndAddr(o))
		if kind == cObjNone {
			continue
		}
		known = true
		switch {
		case a-base < size:
			return unsafe.Pointer(a)
		case a-base == size:
			return unsafe.Pointer(a | cEnd)
		case a < base && base-a <= cBeforeMax && len(originals) == 1:
			return cBeforeStep(a, original)
		}
	}
	if !known {
		if _, _, kind := cObjectOf(a); kind == cObjNone && !rtMemOwned(a) {
			for _, original := range originals {
				if uintptr(original) >= minLegalPointer {
					// Memory that is not Go's.
					return unsafe.Pointer(a)
				}
			}
		}
		// What was added to an integer, and is an address now.
		cIntPtrs.Add(1)
		return unsafe.Pointer(a | cPoison)
	}
	// Out of what every original is in, before it or past its end. C
	// programs make such a pointer and never use it (a limit that is
	// not reached, &s[-1]; what a loop that runs back ends with): it
	// is one that nothing is loaded or stored through, as a pointer
	// that the program made of an integer is, and arithmetic does
	// not bring it back, but for one that is kept (cBefore).
	cOutPtrs.Add(1)
	return unsafe.Pointer(a | cPoison)
}

// cBefore keeps the pointers that arithmetic last took to before the object
// that they were in, which a program may step into it again (op = &ops[-1],
// and then op++ at the end of a loop). The address does not say what
// object it is of, and does not keep it: it may be freed, and another be
// there. So the object is kept here, by a pointer to it, and a step from an
// address that is not here is one from no pointer, as ever. An entry may be
// of two threads' that were stored at once: what it has is a pointer that
// the program had, whatever the address is.
var cBefore [64]struct {
	at uintptr        // the address
	p  unsafe.Pointer // into the object
}

// cBeforeMax is how far before its object an address may be.
const cBeforeMax = 1 << 16

// cBeforeOf returns the pointer to the object that the pointer o, which
// nothing is loaded through, was taken out of, if it is kept.
func cBeforeOf(o uintptr) unsafe.Pointer {
	if o&cPoison == 0 {
		return nil
	}
	o &^= cPoison | cPtrBits
	e := &cBefore[o/goarch.PtrSize%uintptr(len(cBefore))]
	if atomic.Loaduintptr(&e.at) != o {
		return nil
	}
	p := atomic.Loadp(unsafe.Pointer(&e.p))
	if a := uintptr(p) &^ cPtrBits; a < o || a-o > 2*cBeforeMax {
		return nil
	}
	return p
}

// cBeforeStep is the pointer with the address a that arithmetic made of a
// pointer into the object that back is in.
func cBeforeStep(a uintptr, back unsafe.Pointer) unsafe.Pointer {
	base, size, kind := cObjectOf(cEndAddr(uintptr(back)))
	if kind != cObjNone {
		switch {
		case a-base < size:
			return unsafe.Pointer(a)
		case a-base == size:
			return unsafe.Pointer(a | cEnd)
		case a < base && base-a <= cBeforeMax && a >= minLegalPointer:
			if spanOfHeap(base) != nil { // (not a variable of the stack, which moves)
				e := &cBefore[a/goarch.PtrSize%uintptr(len(cBefore))]
				atomicstorep(unsafe.Pointer(&e.p), unsafe.Pointer(base))
				atomic.Storeuintptr(&e.at, a)
			}
		}
	}
	cOutPtrs.Add(1)
	return unsafe.Pointer(a | cPoison)
}

// cOutPtrs counts the pointers that arithmetic took out of their
// objects (checkptrArithmeticC).
var cOutPtrs atomic.Uint64

// checkptrArithmeticC1 is checkptrArithmeticC for a p that is made of
// one pointer, as most are: the compiled code has nothing to put
// anywhere for the call.
func checkptrArithmeticC1(p, original unsafe.Pointer) unsafe.Pointer {
	// The usual one that comes here is in an object of C's that the
	// compiled code could not say for itself, as a large one: the P
	// remembers its span (cHeaderOf).
	if r, a := uintptr(p), uintptr(original); (r|a)&(cPtrBits|cPoison) == 0 && a >= minLegalPointer {
		// (An object of C's is not in the stack: r is what it was.)
		if _, base, size, ok := cHeaderOf(a); ok && r-base <= size {
			if r-base == size {
				return unsafe.Pointer(uintptr(p) | cEnd)
			}
			return p
		}
	}
	o := [1]unsafe.Pointer{original}
	return checkptrArithmeticC(p, o[:])
}

// checkptrAlignmentC is checkptrAlignment for unsafe.Slice and the like
// in a package that is C translated by cmd/cc: the n values of elem at p
// are in one object, each of them whole, and an object of C's is claimed
// for them (cclaim.go).
func checkptrAlignmentC(p unsafe.Pointer, elem *_type, n uintptr) {
	for {
		gp := getg()
		moves := gp.stackMoves
		checkptrAlignmentCMoved(p, elem, n)
		if gp.stackMoves == moves {
			return
		}
	}
}

func checkptrAlignmentCMoved(p unsafe.Pointer, elem *_type, n uintptr) {
	if p == nil || uintptr(p) < minLegalPointer {
		return
	}
	a := uintptr(p)
	if a&(cPoison|cEnd) != 0 {
		if n == 0 || elem.Size_ == 0 {
			return
		}
		throw("checkptr: converted pointer is to the end of its object")
	}
	if s := spanOfHeap(a); s != nil && !s.isUserArenaChunk && s.spanclass.c() {
		i := s.objIndex(a)
		limit := s.base() + i*s.elemsize + s.cSizeOf(i)
		if size := n * elem.Size_; a > limit || size > limit-a || elem.Size_ != 0 && size/elem.Size_ != n {
			throw("checkptr: converted pointer type does not fit in its object")
		}
		if elem.Pointers() && a&(uintptr(min(elem.Align_, goarch.PtrSize))-1) != 0 {
			throw("checkptr: misaligned pointer conversion")
		}
		cClaim(s, i, a, elem, n, false, true)
		return
	}
	checkptrAlign(p, elem, n, false, true)
}

// checkptrConvC is the check of the conversion (*elem)(p) in a package
// that is C translated by cmd/cc, and returns the pointer that the
// conversion gives. That is p, but:
//
//   - a pointer that a value of elem does not fit at, in what it points
//     into, has cEnd: the pointer to the end, as arithmetic gives it,
//     and one to a type that is larger than what is left of the object.
//     C makes both and keeps them; a load or a store through one
//     faults;
//   - a pointer to a union with pointers, or to the value of one, is
//     converted to where what is asked for is (cUnionConv).
//
// Anywhere else a value of elem is whole in the object that p is in: the
// code that uses the pointer is checked no further. In an object of C's the words that the value is over are
// claimed for what elem has there, or were claimed for what is
// compatible with it (cclaim.go); in an object of Go's the object's type
// is (checkptr_compat.go).
func checkptrConvC(p unsafe.Pointer, elem *_type, n uintptr) unsafe.Pointer {
	if cShadowOn && !elem.Pointers() && elem.Align_ > 1 && cShadowClaimScalars(uintptr(p), elem.Size_) {
		return p
	}
	tried := false
	if a := uintptr(p); elem.Pointers() && a >= minLegalPointer && a&(cPtrBits|cPoison) == 0 {
		// (What most conversions are: checkptrConvCMoved's, before
		// anything else is asked, and not asked there again.)
		if cConvPureDataHas(a, elem, false) || cConvFast(a, elem, false) || cConvRangeHas(a, elem, false) {
			return p
		}
		tried = true
	} else if cEnd != 0 && elem.Pointers() && a&(cPtrBits|cPoison) == cEnd && cConvInside(a&^cEnd, elem) {
		return unsafe.Pointer(a &^ cEnd)
	}
	return checkptrConvC1(p, elem, false, tried)
}

// checkptrConvCLoad is checkptrConvC for a conversion whose result the
// compiler knows to be loaded through and nothing else: what is not
// stored through may have integers where the memory has pointers.
func checkptrConvCLoad(p unsafe.Pointer, elem *_type, n uintptr) unsafe.Pointer {
	tried := false
	if a := uintptr(p); elem.Pointers() && a >= minLegalPointer && a&(cPtrBits|cPoison) == 0 {
		if cConvPureDataHas(a, elem, true) || cConvFast(a, elem, true) || cConvRangeHas(a, elem, true) {
			return p
		}
		tried = true
	}
	return checkptrConvC1(p, elem, true, tried)
}

// checkptrConvC1 is the rest of checkptrConvC and checkptrConvCLoad:
// tried says that cConvFast did not take the conversion.
func checkptrConvC1(p unsafe.Pointer, elem *_type, load, tried bool) unsafe.Pointer {
	// (If the stack was copied the address that was looked up is of
	// the old one: checkptrArithmeticC. And if the world was stopped to
	// take pointers away, crepair.go, the words that this claimed may be
	// claimed for something else since, by another thread: that took the
	// pointers of the compiled code away, but not the one that is here.
	// After a repair of its own it is asked once more, and changes
	// nothing then. Nothing after the last look lets the goroutine be
	// stopped before the compiled code has the pointer.)
	for {
		gp := getg()
		moves, repairs := gp.stackMoves, cRepairs.Load()
		r := checkptrConvCMoved(p, elem, load, tried)
		if gp.stackMoves == moves && cRepairs.Load() == repairs {
			return r
		}
		tried = false
	}
}

func checkptrConvCMoved(p unsafe.Pointer, elem *_type, load, tried bool) unsafe.Pointer {
	a := uintptr(p)
	if a < minLegalPointer || a&cPoison != 0 {
		// Null, an integer that C keeps in a pointer, or a pointer
		// that the program was not given.
		return p
	}
	if a&cEnd != 0 {
		// A pointer that nothing is loaded through: to the end of
		// its object, which it stays, or to what was not what its
		// type said, which may be what elem says.
		if !cEndInside(a) {
			return p
		}
	}
	tagged := a&cPtrBits != 0
	a &^= cPtrBits
	p = unsafe.Pointer(a)
	if (tagged || !tried) && elem.Pointers() && cConvFast(a, elem, load) {
		return p
	}
	if tagged {
		return checkptrConvCRest(p, elem, load)
	}
	// What the rest says of a variable of the data that has a type,
	// and of an object that Go allocated as a type, is of the types
	// and of nothing that is in the memory: a conversion that gave
	// its pointer gives it again (cConvPure).
	// (A conversion in the data is kept under its address, once the
	// address is known to be a variable's that has a type: one that
	// is kept is that, whatever ok says.)
	// (The sweep's number from before the object is looked at: what
	// is kept of where the object is holds until the next.)
	gen := atomic.Load(&mheap_.sweepgen)
	k, ok, rg := cConvPureKey(a, elem, load)
	if cConvPureHas(&k) {
		cConvRangeAdd(a, &rg, gen)
		return p
	}
	r := checkptrConvCRest(p, elem, load)
	if r == p && (ok || cConvPureData(a, &k)) {
		cConvPureAdd(&k)
		cConvRangeAdd(a, &rg, gen)
	}
	return r
}

// checkptrConvCRest is checkptrConvCMoved for a pointer without bits
// that cConvFast did not take.
func checkptrConvCRest(p unsafe.Pointer, elem *_type, load bool) unsafe.Pointer {
	a := uintptr(p)
	if !elem.Pointers() && elem.Align_ > 1 && !load {
		// The usual conversion that comes here: to integers, in
		// words of an object of C's that nothing claimed yet, the
		// first use of what malloc gave. They are claimed at once.
		if h, base, size, ok := cHeaderOf(a); ok && a-base < size && elem.Size_ <= size-(a-base) {
			const word = goarch.PtrSize
			lo, hi := alignDown(a, word), alignUp(a+elem.Size_, word)
			w, k := (lo-h.base)/word, (hi-lo)/word
			if k <= 2*cClassPer && cClaimScalars((*cBits)(unsafe.Pointer(h.bits)), w, k) {
				return p
			}
		}
	}
	if cUnionsUsed && elem.Pointers() && !getg().m.cprobe {
		if q := cUnionConv(a, elem); q != nil {
			return q
		}
	}
	s := spanOfHeap(a)
	if s != nil && !s.isUserArenaChunk && s.spanclass.c() {
		i := s.objIndex(a)
		limit := s.base() + i*s.elemsize + s.cSizeOf(i)
		if a > limit {
			checkptrStop("checkptr: converted pointer is past the end of its object")
			return p
		}
		if elem.Size_ > limit-a && !cShortOK(elem, limit-a) {
			return unsafe.Pointer(a | cEnd)
		}
		if elem.Pointers() && a&(uintptr(min(elem.Align_, goarch.PtrSize))-1) != 0 {
			checkptrStop("checkptr: misaligned pointer conversion")
			return p
		}
		cClaim(s, i, a, elem, 1, load, true)
		return p
	}
	// (What is in the heap is no variable of the stack or of the data,
	// and is not looked for among them.)
	if s == nil {
		if base, vsize, typ, typed, state := checkptrVar(a); state != varNone {
			// A variable of the stack or of the data (stackvar.go),
			// or what is in none that is known: the byte after a
			// variable, a frame of the runtime's.
			if state == varUnknown || elem.Size_ > vsize-(a-base) {
				return unsafe.Pointer(a | cEnd)
			}
			if elem.Pointers() && a&(uintptr(min(elem.Align_, goarch.PtrSize))-1) != 0 {
				checkptrStop("checkptr: misaligned pointer conversion")
				return p
			}
			if !typed {
				// Bytes, which a conversion claims.
				checkptrConvVar(a-base, vsize, typ, typed, elem, elem.Size_, load, true)
				return p
			}
			// Its words are what its type says, which no conversion
			// claims: a pointer that is not what is there (one before
			// the first element of an array, made to be compared) is one
			// that nothing is loaded or stored through.
			mp := acquirem()
			was, wasFail := mp.cprobe, mp.cprobeFail
			mp.cprobe, mp.cprobeFail = true, false
			checkptrConvVar(a-base, vsize, typ, typed, elem, elem.Size_, load, true)
			failed := mp.cprobeFail
			mp.cprobe, mp.cprobeFail = was, wasFail
			releasem(mp)
			if failed {
				return unsafe.Pointer(a | cEnd)
			}
			return p
		}
	}
	if s != nil && !s.isUserArenaChunk {
		// An object of Go's: its slot. A variable of C's that Go
		// allocated is its value, and the byte after it is what a
		// pointer to its end is in (cObjectIsC): a pointer there is to
		// the end, as it is in what malloc gave.
		base := s.base() + s.objIndex(a)*s.elemsize
		limit := base + s.elemsize
		typ, tbase := checkptrObjectType(s, base)
		cvar := typ != nil && a >= tbase && cObjectIsC(typ)
		if cvar {
			limit = tbase + (*structtype)(unsafe.Pointer(typ)).Fields[0].Typ.Size_
		}
		if a > limit || elem.Size_ > limit-a {
			return unsafe.Pointer(a | cEnd)
		}
		if typ != nil && a >= tbase && !s.spanclass.c() && (elem.Pointers() || typ.Pointers()) {
			// An object that Go allocated (a variable of C's, a
			// struct that malloc gave as its type), whose words are
			// what its type says, which no conversion claims: a
			// pointer that is not what is there (one before the first
			// element of an array, made to be compared, as FreeType's
			// edge - 1) is one that nothing is loaded or stored
			// through, as a pointer to the end is.
			mp := acquirem()
			was, wasFail := mp.cprobe, mp.cprobeFail
			mp.cprobe, mp.cprobeFail = true, false
			checkptrAlign(p, elem, 1, load, true)
			failed := mp.cprobeFail
			mp.cprobe, mp.cprobeFail = was, wasFail
			releasem(mp)
			if failed {
				return unsafe.Pointer(a | cEnd)
			}
			return p
		}
	}
	if !elem.Pointers() && elem.Align_ == 1 {
		// Bytes, which C looks at everything as.
		checkptrView(p, elem, 1)
		return p
	}
	checkptrAlign(p, elem, 1, load, true)
	return p
}

// checkptrObjectType returns the type that the object at base of the span
// s was allocated for, and where the values of that type begin, or nil if
// it has only a bitmap (a small object of a type that the program made as
// it ran), or no pointers.
func checkptrObjectType(s *mspan, base uintptr) (*_type, uintptr) {
	if s.spanclass.noscan() {
		return nil, 0
	}
	i := s.objIndex(base)
	if s.isFree(i) {
		// A pointer kept from before: its first word is not a type.
		return nil, 0
	}
	if heapBitsInSpan(s.elemsize) {
		// No header: the span has what it was allocated for
		// (mobjtypes.go), unless that is a type without a number.
		return s.objType(i), base
	}
	if s.spanclass.sizeclass() != 0 {
		// The object begins with its type.
		return *(**_type)(unsafe.Pointer(base)), base + gc.MallocHeaderSize
	}
	return (*_type)(atomic.Loadp(unsafe.Pointer(&s.largeType))), base
}

// checkptrView is the check of (*[n]elem)(p) for a type that needs no
// other: its alignment is 1, and p is not known to the compiler to point
// to anything in particular.
func checkptrView(p unsafe.Pointer, elem *_type, n uintptr) {
	if p == nil {
		return
	}
	s := spanOfHeap(uintptr(p))
	if s == nil || s.isUserArenaChunk {
		return
	}
	base := s.base() + s.objIndex(uintptr(p))*s.elemsize
	checkptrFits(s, base, uintptr(p), n*elem.Size_)
	if typ, tbase := checkptrObjectType(s, base); typ != nil {
		checkptrWhole(typ, tbase, base+s.elemsize, uintptr(p), elem, n*elem.Size_)
	} else if wholeBitsEnabled {
		checkptrWholeSmall(s, base, uintptr(p), elem, n*elem.Size_)
	}
}

// checkptrFits stops the program if the size bytes at p, in the object
// at base of s, are not all in it: (*[1 << 30]byte)(p) is a pointer that
// an index goes anywhere with. (What is sliced at once,
// (*[1 << 30]byte)(p)[:n:n], is asked about as its n bytes.)
func checkptrFits(s *mspan, base, p, size uintptr) {
	limit := base + s.elemsize
	if s.spanclass.c() {
		limit = base + s.cSizeOf(s.objIndex(p))
	}
	if p > limit || size > limit-p {
		checkptrStop("checkptr: converted pointer straddles multiple allocations")
	}
}

// checkptrViewKept is checkptrView for a conversion of a package of Go's
// whose result is not only loaded through, and for the elements of
// unsafe.Slice(p, n): bytes that are kept may be stored through, so
// they are over no pointer, as other integers are (checkptr_compat.go).
// The view is compared as far as the object goes: (*[1<<30]byte)(p) is
// a type that is longer than what it is over.
func checkptrViewKept(p unsafe.Pointer, elem *_type, n uintptr) {
	if p == nil {
		return
	}
	s := spanOfHeap(uintptr(p))
	if s == nil {
		// A variable of the stack or of the data has its type
		// (stackvar.go).
		if base, vsize, typ, typed, state := checkptrVarAt(p); state == varFound {
			checkptrConvVar(uintptr(p)-base, vsize, typ, typed, elem, n*elem.Size_, false, false)
		}
		return
	}
	if s.isUserArenaChunk {
		return
	}
	base := s.base() + s.objIndex(uintptr(p))*s.elemsize
	size := n * elem.Size_
	checkptrFits(s, base, uintptr(p), size)
	if s.spanclass.c() {
		// (The words of an object of C's are what they are
		// claimed for, and bytes claim nothing: cclaim.go.)
		return
	}
	if s.spanclass.noscan() && !elem.Pointers() {
		return
	}
	typ, tbase := checkptrObjectType(s, base)
	if typ != nil {
		if typ == elem && uintptr(p) >= tbase && (uintptr(p)-tbase)%elem.Size_ == 0 {
			// What the object was allocated as.
			return
		}
		k := checkptrPassedKey{uintptr(unsafe.Pointer(typ)), uintptr(unsafe.Pointer(elem)), uintptr(p) - tbase, size, base + s.elemsize - tbase, 0}
		if checkptrPassed(&k) {
			return
		}
		checkptrWhole(typ, tbase, base+s.elemsize, uintptr(p), elem, size)
		checkptrCompat(typ, tbase, base+s.elemsize, uintptr(p), elem, size, false, false)
		checkptrPass(&k)
		return
	}
	if wholeBitsEnabled {
		checkptrWholeSmall(s, base, uintptr(p), elem, size)
	}
	if s.spanclass.noscan() || heapBitsInSpan(s.elemsize) {
		checkptrPointers(s, uintptr(p), elem, n, false)
	}
}

// checkptrPartial is called where the compiler knows that a conversion
// makes a view of part of a string, a slice or an interface, if p is not
// nil: a nil pointer views nothing. It cannot move the stack, as exposeptr
// cannot, since it runs between the conversions of a call's arguments.
//
//go:nosplit
func checkptrPartial(p unsafe.Pointer) {
	if p != nil {
		throw(checkptrPartialMsg)
	}
}

const checkptrPartialMsg = "checkptr: converted pointer is a partial view of a string, a slice or an interface"

// The state of a word of memory, for the check that a view of it does not
// take part of a string, a slice or an interface. A view is whole if each
// of its words has the state the memory has where the memory holds one.
const (
	wordPlain      = 0b00 // not part of a whole value
	wordSliceFirst = 0b01 // the first word of a slice
	wordCont       = 0b10 // a later word of a whole value
	wordFirst      = 0b11 // the first word of a string, an interface or a whole struct
)

// wordState returns the state of the word at offset off of a value of
// type t.
func wordState(t *_type, off uintptr) uint8 {
	for {
		if !t.Pointers() {
			return wordPlain
		}
		switch t.Kind() {
		case abi.String, abi.Interface:
			if off == 0 {
				return wordFirst
			}
			return wordCont
		case abi.Slice:
			if off == 0 {
				return wordSliceFirst
			}
			return wordCont
		case abi.Array:
			a := (*arraytype)(unsafe.Pointer(t))
			if a.Len == 0 || a.Elem.Size_ == 0 {
				return wordPlain
			}
			off %= a.Elem.Size_
			t = a.Elem
		case abi.Struct:
			if isWholeStruct(t) || isABIInterface(t) {
				if off == 0 {
					return wordFirst
				}
				return wordCont
			}
			st := (*structtype)(unsafe.Pointer(t))
			var in *abi.StructField
			for i := range st.Fields {
				f := &st.Fields[i]
				if f.Typ.Size_ != 0 && f.Offset <= off && off < f.Offset+f.Typ.Size_ {
					in = f
					break
				}
			}
			if in == nil {
				return wordPlain
			}
			off -= in.Offset
			t = in.Typ
		default:
			return wordPlain
		}
	}
}

// isABIInterface reports whether the struct type t is internal/abi's
// description of an interface, which is the same words, or the shape of
// one, which is what generic code has for it: it is known by its fields.
func isABIInterface(t *_type) bool {
	st := (*structtype)(unsafe.Pointer(t))
	if len(st.Fields) != 3 {
		return false
	}
	f := st.Fields
	if f[1].Typ.Kind() != abi.UnsafePointer || f[2].Typ.Kind() != abi.Complex128 ||
		f[1].Name.Name() != "Data" || f[2].Name.Name() != "Inline" {
		return false
	}
	switch f[0].Typ {
	case abi.TypeOf((*abi.Type)(nil)), abi.TypeOf((*abi.ITab)(nil)):
		return true
	}
	return f[0].Name.Name() == "_" && f[0].Typ.Kind() == abi.UnsafePointer && st.PkgPath.Name() == "internal/abi"
}

// wholeStringAt reports whether a string begins at offset off of a value
// of type t.
func wholeStringAt(t *_type, off uintptr) bool {
	for {
		switch t.Kind() {
		case abi.String:
			return off == 0
		case abi.Array:
			a := (*arraytype)(unsafe.Pointer(t))
			if a.Len == 0 || a.Elem.Size_ == 0 {
				return false
			}
			off %= a.Elem.Size_
			t = a.Elem
		case abi.Struct:
			st := (*structtype)(unsafe.Pointer(t))
			var in *abi.StructField
			for i := range st.Fields {
				f := &st.Fields[i]
				if f.Typ.Size_ != 0 && f.Offset <= off && off < f.Offset+f.Typ.Size_ {
					in = f
					break
				}
			}
			if in == nil {
				return false
			}
			off -= in.Offset
			t = in.Typ
		default:
			return false
		}
	}
}

// checkptrWhole checks that the view of size bytes at p, of values of type
// elem, is not of part of a string, a slice or an interface of the object
// that ends at limit, which holds values of type typ from tbase on.
func checkptrWhole(typ *_type, tbase, limit, p uintptr, elem *_type, size uintptr) {
	if !typ.HoldsWhole() {
		return
	}
	obj := wholeObject{typ: typ, tbase: tbase}
	checkptrWholeIn(&obj, limit, p, elem, size)
}

// A wholeObject gives the states of the words of an object: from the type
// it records, or from its span's bitmap (mwholebits.go).
type wholeObject struct {
	typ   *_type
	bits  *wholeBits
	tbase uintptr // where the object's values begin
	sbase uintptr // the base of its span, with bits
}

// state returns the state of the word at offset off from tbase.
func (o *wholeObject) state(off uintptr) uint8 {
	if o.typ != nil {
		return wordState(o.typ, off%o.typ.Size_)
	}
	return o.bits.state((o.tbase + off - o.sbase) / goarch.PtrSize)
}

// checkptrWholeIn is the comparison of the view with the object that ends
// at limit. It goes by words: where the object has a whole value, the view
// must have the same state, and the word after the view must not be the
// rest of a value that the view began. A view of plain memory may have any
// type.
func checkptrWholeIn(o *wholeObject, limit, p uintptr, elem *_type, size uintptr) {
	if size == 0 || p < o.tbase || p >= limit {
		return
	}
	const word = goarch.PtrSize
	lo := p - o.tbase
	if size > limit-p {
		// A type longer than the object, as (*[1<<30]byte)(p) has.
		// The object may have room past its last value, which
		// holds nothing: go no further than the value p is in.
		if o.typ != nil {
			limit = min(limit, o.tbase+(lo/o.typ.Size_+1)*o.typ.Size_)
		}
		size = limit - p
	}
	aligned := lo&(word-1) == 0
	end := alignUp(lo+size, word)
	excused := ^uintptr(0) // the third word of a slice viewed as a string
	beyond := ^uintptr(0)  // the third word of a string viewed as a slice
	wasPlain := false
	for w := lo &^ (word - 1); w < end; w += word {
		have := o.state(w)
		var want uint8
		if aligned {
			want = wordState(elem, (w-lo)%elem.Size_)
		}
		// A value of the view is over one whole value or over plain
		// memory, not partly each, as an interface over a string and
		// the two words after it would be.
		if want == wordCont && (have == wordPlain) != wasPlain && w != beyond {
			throw(checkptrPartialMsg)
		}
		wasPlain = have == wordPlain
		if have == want || have == wordPlain || w == excused && want == wordPlain {
			continue
		}
		// Where a slice is three words, a string is its first two,
		// and the one may be viewed as the other.
		if !abi.SlicePacked && aligned {
			if have == wordSliceFirst && want == wordFirst && wholeStringAt(elem, (w-lo)%elem.Size_) {
				excused = w + 2*word
				continue
			}
			// (A string is two words: what is first and has no
			// third word is one.)
			if have == wordFirst && want == wordSliceFirst && (o.tbase+w+2*word >= limit || o.state(w+2*word) != wordCont) {
				beyond = w + 2*word
				continue
			}
		}
		throw(checkptrPartialMsg)
	}
	if end == excused {
		end += word
	}
	if o.tbase+end < limit && o.state(end) == wordCont {
		throw(checkptrPartialMsg)
	}
}

// checkptrStraddles reports whether the first size-bytes of memory
// addressed by ptr is known to straddle more than one Go allocation.
func checkptrStraddles(ptr unsafe.Pointer, size uintptr) bool {
	if size <= 1 {
		return false
	}

	// Check that add(ptr, size-1) won't overflow. This avoids the risk
	// of producing an illegal pointer value (assuming ptr is legal).
	if uintptr(ptr) >= -(size - 1) {
		return true
	}
	end := add(ptr, size-1)

	// gd: a variable of the stack or of the data is what its table
	// says (stackvar.go). What is in no variable that is known is not
	// known to straddle anything, if its end is no more known.
	if gp := getg(); gp.stack.lo <= uintptr(ptr) && uintptr(ptr) < gp.stack.hi || spanOfHeap(uintptr(ptr)) == nil {
		switch base, vsize, _, _, state := checkptrVarAt(ptr); state {
		case varFound:
			return size > vsize-(uintptr(ptr)-base)
		case varUnknown:
			_, _, _, _, state := checkptrVarAt(end)
			return state != varUnknown
		}
	}

	// TODO(mdempsky): Detect when [ptr, end] contains Go allocations,
	// but neither ptr nor end point into one themselves.

	return checkptrBase(ptr) != checkptrBase(end)
}

// checkptrPastC reports whether the size bytes at ptr, which is in an
// object of C's (cspan.go), go past where the object ends: that is
// where C asked for it to end, not where its slot does, which is all
// that checkptrStraddles knows. unsafe.Slice and unsafe.String ask, so
// that every element of what they return is in the object.
func checkptrPastC(ptr unsafe.Pointer, size uintptr) bool {
	s := spanOfHeap(uintptr(ptr))
	if s == nil || !s.spanclass.c() {
		return false
	}
	i := s.objIndex(uintptr(ptr))
	off := uintptr(ptr) - (s.base() + i*s.elemsize)
	n := s.cSizeOf(i)
	return off > n || size > n-off
}

func checkptrArithmetic(p unsafe.Pointer, originals []unsafe.Pointer) {
	// (A program with C in it keeps small integers in pointers, and
	// adds to a null pointer: c23AllowIntegers.)
	if 0 < uintptr(p) && uintptr(p) < minLegalPointer && debug.invalidptr != 0 {
		throw("checkptr: pointer arithmetic computed bad pointer value")
	}

	// Check that if the computed pointer p points into a heap
	// object, then one of the original pointers must have pointed
	// into the same object.
	//
	// gd: the usual case first, with the span looked for once: p is
	// in an object of the heap, and so is one of the originals.
	var s *mspan
	if gp := getg(); uintptr(p) < gp.stack.lo || uintptr(p) >= gp.stack.hi {
		s = spanOfHeap(uintptr(p))
	}
	if s != nil {
		i := s.objIndex(uintptr(p))
		base := s.base() + i*s.elemsize
		// What malloc gave C (cspan.go) ends where C asked
		// it to, and a pointer of C's is to its object or
		// to the end of it.
		if s.spanclass.c() && uintptr(p)-base > s.cSizeOf(i) {
			throw("checkptr: pointer arithmetic result is past the end of its object")
		}
		for _, original := range originals {
			if uintptr(original)-base < s.elemsize {
				return
			}
		}
	} else {
		// gd: a variable of the stack or of the data is one
		// allocation (stackvar.go): p is in the variable that an
		// original is in, or at its end.
		switch base, size, _, _, state := checkptrVarAt(p); state {
		case varNone:
			// Memory that is not Go's: what arithmetic on a
			// pointer to a variable does not give.
			// (But the end of the last variable of a part of
			// the data.)
			if len(originals) != 0 && checkptrAllVars(originals) && !checkptrVarEnd(p, originals) {
				throw("checkptr: pointer arithmetic result points to invalid allocation")
			}
			// Nor what arithmetic on pointers to objects of
			// the heap gives: p is in none of their objects,
			// and what it is the address of, if anything, is
			// not the program's: another thread's stack, what
			// the runtime keeps outside the heap. (An integer
			// that is no address, which C makes of a pointer
			// less itself, is let be.)
			if uintptr(p) >= minLegalPointer && len(originals) > 0 {
				left := true
				for _, original := range originals {
					if spanOfHeap(uintptr(original)) == nil {
						left = false
						break
					}
				}
				if left {
					throw("checkptr: pointer arithmetic result is outside the object it was computed from")
				}
			}
			// What is left is memory that is not Go's, which the
			// system gave the program: not what the runtime
			// keeps for itself (rtmem.go).
			if uintptr(p) >= minLegalPointer && rtMemOwned(uintptr(p)) {
				throw("checkptr: pointer is to memory of the runtime's own")
			}
			return
		case varFound:
			// (base is of the stack as it is now: it is compared
			// before anything is called.)
			for _, original := range originals {
				if uintptr(original)-base <= size {
					return
				}
			}
			// An integer that was kept is a pointer again if it
			// is in a variable of the data whose address the
			// program took as an integer, as for an object of
			// the heap below.
			if len(originals) == 0 && dataVarExposed(uintptr(p)) {
				return
			}
		case varUnknown:
			// An address of the stack or of the data that is in
			// no variable that is known, as the end of a
			// variable may be, and what is in a frame that has no
			// table: p is what an original is, which is no
			// arithmetic, or the end of the variable that one is
			// in.
			for _, original := range originals {
				if original == p {
					return
				}
			}
		}
		if checkptrVarEnd(p, originals) {
			return
		}
		throw("checkptr: pointer arithmetic result points to invalid allocation")
	}

	base := checkptrBase(p)
	for _, original := range originals {
		if base == checkptrBase(original) {
			return
		}
	}

	// gd: an integer that was kept is a pointer again if it is in an
	// object of the heap whose address the program took as an integer:
	// see exposeptr.
	if checkptrExposed(uintptr(p)) {
		return
	}

	throw("checkptr: pointer arithmetic result points to invalid allocation")
}

// checkptrVarEnd reports whether p is the end of a variable of the stack
// or of the data that one of originals is in: the address that follows
// the variable, which is in another one or in none.
func checkptrVarEnd(p unsafe.Pointer, originals []unsafe.Pointer) bool {
	for _, original := range originals {
		if base, size, _, _, state := checkptrVarAt(original); state == varFound && uintptr(p)-base == size {
			return true
		}
	}
	return false
}

// checkptrInVar reports whether v is an address of the stack that is
// running, or one in a variable of the program's data.
func checkptrInVar(v uintptr) bool {
	if gp := getg(); gp.stack.lo <= v && v < gp.stack.hi {
		return true
	}
	_, _, _, _, state := dataVarAt(v)
	return state == varFound
}

// checkptrAllVars reports whether each of originals is an address of the
// stack that is running or of the program's data.
func checkptrAllVars(originals []unsafe.Pointer) bool {
	for _, original := range originals {
		if gp := getg(); gp.stack.lo <= uintptr(original) && uintptr(original) < gp.stack.hi {
			continue
		}
		if _, _, _, _, state := dataVarAt(uintptr(original)); state == varNone {
			return false
		}
	}
	return true
}

// Exposed objects.
//
// Go's rules for unsafe.Pointer let an integer become a pointer only in
// the expression that made it of one. Code written as C is keeps
// addresses in integers: a handle in a uintptr field, an argument of a
// callback. So a pointer may also be made of an integer that is the
// address of something in an object of the heap that is exposed: one whose
// address the program made an integer of, and kept. Compiled code calls
// exposeptr where it converts a pointer to a uintptr that outlives the
// expression. The object is no more alive for it: when it is freed the
// integer is the address of nothing, and of nothing exposed if the memory
// is used again.
//
// This is what C calls an exposed address (PNVI-ae): an integer gives no
// access to an object that never gave its address away.

// exposeptr marks the object of the heap that p points into as exposed.
//
// It cannot move the stack: the compiler calls it between the conversions
// of the arguments of a call, and an address of the stack that one of them
// made an integer of, for a system call to write to, must stay the
// address of the variable until the call (syscall.SyscallN and the like
// are nosplit for the same reason). So it is nosplit, and marks on the
// system stack.
//
//go:linkname exposeptr
//go:nosplit
func exposeptr(p unsafe.Pointer) {
	if p == nil {
		return
	}
	s := spanOfHeap(uintptr(p))
	if s == nil {
		// A variable of the data is exposed as an object is
		// (datavar.go). One of the stack is not: an integer is not
		// made a pointer to it again but where it was made of one.
		if gp := getg(); uintptr(p) < gp.stack.lo || uintptr(p) >= gp.stack.hi {
			dataVarExpose(uintptr(p))
		}
		return
	}
	if s.isUserArenaChunk {
		return
	}
	i := s.objIndex(uintptr(p))
	if bits := (*gcBits)(atomic.Loadp(unsafe.Pointer(&s.exposedBits))); bits != nil && atomic.Load8(bits.bytep(i/8))&(uint8(1)<<(i%8)) != 0 {
		return
	}
	systemstack(func() {
		exposeobj(s, i)
	})
	KeepAlive(p)
}

// exposeobj marks object i of s as exposed.
//
//go:systemstack
func exposeobj(s *mspan, i uintptr) {
	mask := uint8(1) << (i % 8)
	// The sweeper replaces the bitmap, so the span must be swept and
	// stay so: as for the bits of shared.go.
	mp := acquirem()
	s.ensureSwept()
	lock(&s.speciallock)
	bits := (*gcBits)(atomic.Loadp(unsafe.Pointer(&s.exposedBits)))
	if bits == nil {
		bits = newMarkBits(uintptr(s.nelems))
		atomic.StorepNoWB(unsafe.Pointer(&s.exposedBits), unsafe.Pointer(bits))
	}
	if !s.isFree(i) {
		atomic.Or8(bits.bytep(i/8), mask)
	}
	unlock(&s.speciallock)
	releasem(mp)
}

// checkptrExposed reports whether p is in an exposed object of the heap,
// which the caller makes a pointer to.
//
// The integer kept nothing alive, so the collector may have found the
// object dead and not have swept it yet: its span is swept first, which
// frees it, and takes away that it was exposed. And while the collector
// marks, the pointer may be the only one to the object, in a stack that
// was looked at already: the object is marked, as it is when a weak
// pointer to it is made a strong one (internal_weak_runtime_makeStrongFromWeak).
func checkptrExposed(p uintptr) bool {
	s := spanOfHeap(p)
	if s == nil || s.isUserArenaChunk {
		return false
	}
	if atomic.Loadp(unsafe.Pointer(&s.exposedBits)) == nil {
		return false
	}
	mp := acquirem()
	s.ensureSwept()
	ok := false
	if bits := (*gcBits)(atomic.Loadp(unsafe.Pointer(&s.exposedBits))); bits != nil {
		i := s.objIndex(p)
		ok = !s.isFree(i) && atomic.Load8(bits.bytep(i/8))&(1<<(i%8)) != 0
	}
	if ok && gcphase != _GCoff {
		shade(p)
	}
	releasem(mp)
	return ok
}

// checkptrBase returns the base address for the allocation containing
// the address p.
//
// Importantly, if p1 and p2 point into the same variable, then
// checkptrBase(p1) == checkptrBase(p2). However, the converse/inverse
// is not necessarily true as allocations can have trailing padding,
// and multiple variables may be packed into a single allocation.
//
// checkptrBase should be an internal detail,
// but widely used packages access it using linkname.
// Notable members of the hall of shame include:
//   - github.com/bytedance/sonic
//
// Do not remove or change the type signature.
// See go.dev/issue/67401.
//
//go:linkname checkptrBase
func checkptrBase(p unsafe.Pointer) uintptr {
	// gd: a variable of the stack, or of the program's data, is an
	// allocation, and its address is the base (stackvar.go). An
	// address of the stack or of the data that is in no variable
	// that is known is its own base, which is that of nothing else.
	// (The base of a variable of the stack is its address in the
	// stack as it is now: the checks here do not go by it, since it
	// is another once the stack has moved.)
	gp := getg()
	stack := gp.stack.lo <= uintptr(p) && uintptr(p) < gp.stack.hi
	if !stack {
		// heap (must check after stack because of #35068)
		// (Not findObject: it throws for a pointer into a span that
		// was freed, which an integer kept from before may well be;
		// that is for this check to say, or not, as for any other
		// address.)
		if s := spanOfHeap(uintptr(p)); s != nil {
			return s.base() + s.objIndex(uintptr(p))*s.elemsize
		}
	}
	switch base, _, _, _, state := checkptrVarAt(p); state {
	case varFound:
		return base
	case varUnknown:
		return uintptr(p)
	}
	if stack {
		// The system's stack.
		return 1
	}
	return 0
}

// reflect_checkptr is the check of the conversion (*t)(p) for
// reflect.NewAt.
//
//go:linkname reflect_checkptr reflect.checkptr
func reflect_checkptr(p unsafe.Pointer, t *_type) {
	if GOARCH != "wasm" { // see cmd/compile/internal/base/flag.go
		checkptrAlignment(p, t, 1)
	}
}

// cShortMin is the size from which the array that a struct of C's ends
// with is one that the struct may be allocated without all of: the
// "unlimited" vector that a program declares with a length it never
// allocates,
//
//	struct match { ...; size_t ovector[131072]; };
//	m = malloc(offsetof(struct match, ovector) + 2*n*sizeof(size_t));
//
// cmd/cc knows the same number (its shortStruct): the elements of such
// an array are reached with arithmetic that is checked, and a value of
// the struct is copied after c23Whole.
const cShortMin = 64 << 10

// cShortOK reports whether a pointer to elem may be to room bytes of an
// object, fewer than elem has: elem ends with an array of cShortMin
// bytes or more, and what is before the array fits.
func cShortOK(elem *_type, room uintptr) bool {
	if elem.Kind() != abi.Struct {
		return false
	}
	st := (*structtype)(unsafe.Pointer(elem))
	if len(st.Fields) == 0 {
		return false
	}
	f := &st.Fields[len(st.Fields)-1]
	return f.Typ.Kind() == abi.Array && f.Typ.Size_ >= cShortMin && f.Offset <= room
}

// cShortHead is the size of what is before the array that cShortOK says
// elem may be without, or of all of elem if that is not what it ends with.
// Only that is claimed by a conversion to a pointer to elem where not all
// of elem fits: a program may have several such values one after the other
// in the object (PCRE2's frames), each as long as it needs the array to be.
// The array's words are claimed where a pointer to them is made (cmd/cc's
// shortConv, and the arithmetic's conversions).
func cShortHead(elem *_type) uintptr {
	if elem.Kind() != abi.Struct {
		return elem.Size_
	}
	st := (*structtype)(unsafe.Pointer(elem))
	if len(st.Fields) == 0 {
		return elem.Size_
	}
	f := &st.Fields[len(st.Fields)-1]
	if f.Typ.Kind() != abi.Array || f.Typ.Size_ < cShortMin {
		return elem.Size_
	}
	return f.Offset
}

// c23Whole is called before a value of n bytes is loaded or stored
// whole through p, a pointer to a struct that may be allocated short
// (cShortOK): all of it is to be in the object.
//
//go:linkname c23Whole
func c23Whole(p unsafe.Pointer, n uintptr) {
	a := uintptr(p)
	if a < minLegalPointer || a&(cPoison|cEnd) != 0 {
		return // the copy faults
	}
	for {
		gp := getg()
		moves := gp.stackMoves
		a = uintptr(p) &^ cPtrBits
		base, size, kind := cObjectOf(a)
		part := kind != cObjNone && (a-base > size || n > size-(a-base))
		if gp.stackMoves != moves {
			continue // (asked again: cByteOverAt)
		}
		if part {
			throw("checkptr: a value is copied that its object does not have all of")
		}
		return
	}
}

// The conversions of C's pointers whose check is of types only.
//
// checkptrConvCMoved looks at the memory that a pointer is converted
// in: an object of C's has what its words were claimed for, which
// changes, and a variable of the stack is there for as long as its
// frame. But two kinds of memory are what their types say for good, and
// no conversion claims anything in them:
//
//   - a variable of the program's data that has a type (a vtable of
//     C++'s, which every call of a virtual function converts a pointer
//     into): the check of a conversion at an address in it to a type
//     says the same each time;
//   - an object that Go allocated as a type (a variable of C's that is
//     in the heap, the array of a slice): the check of a conversion at
//     an offset in a value of that type that is whole in the object
//     says the same in every such object, and in each of its values.
//
// Whether a union is there is of the types too, and of the unions of
// the data that the runtime was told of, whose number is part of what
// is kept. So a P keeps the conversions of the two kinds that gave the
// pointer they were given (cConvPure), and one of them is not checked
// again. What is kept says nothing of a conversion that a probe makes
// (mp.cprobe), which is not looked up and not kept.
type cConvPure struct {
	at   uintptr // the address in the data, or the type of the object
	elem uintptr // *_type
	more uintptr // cConvPureLoad, and: the unions of the data (cConvPureIsData), or the offset and the extent of the object
}

const (
	cConvPureLoad   = 1 << 63
	cConvPureIsData = 1 << 62
	cConvPureOff    = 1 << 24 // offsets less than this
	cConvPureExtent = 1 << 36 // extents less than this
)

// cConvPureKey returns what is kept of the conversion of a to a pointer
// to elem, and whether a is in an object that Go allocated as a type,
// in its first value: if not, k is of an address of the data, which a
// may be or not (cConvPureData).
func cConvPureKey(a uintptr, elem *_type, load bool) (k cConvPure, object bool, rg cConvRange) {
	k.elem = uintptr(unsafe.Pointer(elem))
	if load {
		k.more = cConvPureLoad
	}
	if getg().m.cprobe {
		return k, false, rg
	}
	s := spanOfHeap(a)
	if s == nil {
		k.at = a
		k.more |= cConvPureIsData | uintptr(cUnionGlobals.n.Load())
		return k, false, rg
	}
	if s.isUserArenaChunk || s.spanclass.c() {
		return k, false, rg
	}
	base := s.base() + s.objIndex(a)*s.elemsize
	typ, tbase := checkptrObjectType(s, base)
	if typ == nil || a < tbase {
		return k, false, rg
	}
	off, extent := a-tbase, base+s.elemsize-tbase
	lo, hi, stride := a, a+1, uintptr(1)
	if size := typ.Size_; size != 0 && size < 1<<32 && extent/size > 1 && !cObjectIsC(typ) {
		// (Every value of the array that is whole in the object has
		// the conversion at the same place in it.)
		lo, hi, stride = tbase+off%size, tbase+extent/size*size, size
	}
	if size := typ.Size_; size != 0 && off >= size && !cObjectIsC(typ) {
		// A later value of an array of the type (the elements of a
		// slice, which a vector of C++'s is walked over by): the
		// check says of a conversion in one value that is whole in
		// the object what it says of it in the first.
		i := off / size
		if (i+1)*size > extent {
			return k, false, rg
		}
		off -= i * size
	}
	if off >= cConvPureOff || extent >= cConvPureExtent || elem.Size_ > typ.Size_ || off > typ.Size_-elem.Size_ {
		return k, false, rg
	}
	k.at = uintptr(unsafe.Pointer(typ))
	k.more |= off | extent<<24
	rg = cConvRange{lo: lo, hi: hi, elem: k.elem, stride: uint32(stride)}
	if load {
		rg.elem |= 1
	}
	return k, true, rg
}

// cConvPureData reports whether a, which is in no object of the heap,
// is in a variable of the data that has a type: k is then of it.
func cConvPureData(a uintptr, k *cConvPure) bool {
	if k.at != a || k.more&cConvPureIsData == 0 {
		return false
	}
	if gp := getg(); gp.stack.lo <= a && a < gp.stack.hi || gp.m.cprobe {
		return false
	}
	_, _, _, typed, state := checkptrVar(a)
	return state == varFound && typed
}

// cConvPureDataHas reports whether a is in the program's data and the
// conversion at a to a pointer to elem is kept: asked before anything is
// looked up, for the load from a vtable that every virtual call makes.
func cConvPureDataHas(a uintptr, elem *_type, load bool) bool {
	if md := &firstmoduledata; a < md.noptrdata || a >= md.enoptrbss || getg().m.cprobe {
		return false
	}
	k := cConvPure{at: a, elem: uintptr(unsafe.Pointer(elem)), more: cConvPureIsData | uintptr(cUnionGlobals.n.Load())}
	if load {
		k.more |= cConvPureLoad
	}
	return cConvPureHas(&k)
}

// A cConvRange is where in an object that Go allocated as a type a
// conversion that cConvPure keeps passed: at lo, and at every stride
// bytes after it that is before hi, the same place in each value of the
// array that the object is. A P keeps them by the page of the address
// and the type, and asks them once the object is known not to be C's: what a loop that steps a pointer of
// C++'s through a vector converts is found by two comparisons and a
// division, with nothing looked up.
//
// The object is the one that was looked at for as long as it is not
// freed, and nothing frees it before the next sweep begins, since a
// pointer of the program's was in it after the last began: gen is the
// sweep's number (mheap_.sweepgen) from before the object was looked
// at, and what has another is not used.
type cConvRange struct {
	lo, hi uintptr
	elem   uintptr // *_type, and 1 if the conversion is one that is loaded through only
	stride uint32
	gen    uint32
}

func (pp *p) cConvRangeSlot(a, elem uintptr) *cConvRange {
	h := a/pageSize ^ elem>>5 ^ elem
	return &pp.cConvRanges[h%uintptr(len(pp.cConvRanges))]
}

// cConvRangeHas reports whether the conversion of a to a pointer to
// elem is at a place of an object of Go's that is kept.
func cConvRangeHas(a uintptr, elem *_type, load bool) bool {
	e := uintptr(unsafe.Pointer(elem))
	if load {
		e |= 1
	}
	mp := acquirem()
	ok := false
	if pp := mp.p.ptr(); pp != nil && !mp.cprobe {
		r := pp.cConvRangeSlot(a, e)
		ok = r.elem == e && a-r.lo < r.hi-r.lo && uint32(a-r.lo)%r.stride == 0 && r.gen == atomic.Load(&mheap_.sweepgen)
	}
	releasem(mp)
	return ok
}

// cConvRangeAdd keeps r, if cConvPureKey made one, for the page that
// a is in.
func cConvRangeAdd(a uintptr, r *cConvRange, gen uint32) {
	if r.elem == 0 || r.hi-r.lo >= 1<<32 || runtimeFreegcEnabled {
		return
	}
	mp := acquirem()
	if pp := mp.p.ptr(); pp != nil && !mp.cprobe {
		r.gen = gen
		*pp.cConvRangeSlot(a, r.elem) = *r
	}
	releasem(mp)
}

func (pp *p) cConvPureSlot(k *cConvPure) *cConvPure {
	h := k.at>>3 ^ k.at>>11 ^ k.elem>>5 ^ k.more
	return &pp.cConvPures[h%uintptr(len(pp.cConvPures))]
}

// cConvPureHas reports whether the conversion k gave its pointer
// before.
func cConvPureHas(k *cConvPure) bool {
	mp := acquirem()
	pp := mp.p.ptr()
	ok := pp != nil && k.at != 0 && *pp.cConvPureSlot(k) == *k
	releasem(mp)
	return ok
}

// cConvPureAdd keeps that the conversion k gave its pointer.
func cConvPureAdd(k *cConvPure) {
	mp := acquirem()
	if pp := mp.p.ptr(); pp != nil && k.at != 0 && !mp.cprobe {
		*pp.cConvPureSlot(k) = *k
	}
	releasem(mp)
}
