// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"internal/goarch"
	"internal/runtime/atomic"
	"unsafe"
)

// A cPlan is what a conversion of a pointer to its type claims each word
// of a value of a type for (cClaim): the class, the id of the type of a
// pointer, and whether a union begins there or has its UnionRef there
// (cUnionID). It is the same for every conversion to the type, and
// working it out walks the type for each word, so it is worked out once
// and kept, for the types of a few words or more that have pointers.
type cPlan struct {
	elem   *_type
	c      bool // the conversion is C's (cWant)
	unions bool // cUnionRefType was set when it was made
	nwords uintptr
	words  *cPlanWord // nwords of them
	// For cConvFast: the classes of the words as they are in a
	// span's bits, cClassPer in each, and which words have an id
	// (a pointer of a type, a union's): nids of them.
	cls  *uint64
	nids uintptr
	ids  *cPlanID
}

// A cPlanID is a word of a plan that has an id, and the id.
type cPlanID struct {
	word, id uint32
}

// classes returns the classes of the cClassPer words from the
// g*cClassPer'th.
func (pl *cPlan) classes(g uintptr) uint64 {
	return *(*uint64)(add(unsafe.Pointer(pl.cls), g*8))
}

// word returns the plan of the k'th word.
func (pl *cPlan) word(k uintptr) *cPlanWord {
	return (*cPlanWord)(add(unsafe.Pointer(pl.words), k*unsafe.Sizeof(cPlanWord{})))
}

type cPlanWord struct {
	want, id uint32
	union    bool
}

// cPlanMaxWords is the most words of a type that has a cPlan: Godot's
// classes (a Control, a Node) are thousands of bytes, its canvas
// renderer half a million (an array of 65536 pointers, converted to
// by each call of a method of it through a pointer to a function), and
// a conversion to one that has no plan walks the type for each of its
// words.
const cPlanMaxWords = 1 << 20

// cPlans is where the cPlans are kept: a table of the types' addresses,
// open addressing, in which a plan stays once it is in (as many as the
// types that are converted to, which is what persistentalloc is for). A
// type that finds the table full of others has no plan.
const cPlanSlots = 1 << 16

var cPlans *[cPlanSlots]unsafe.Pointer

// cPlanOf returns the cPlan of elem, a type with pointers and at most
// cPlanMaxWords words, for a conversion that is C's if c is set: nil if
// it has no plan.
func cPlanOf(elem *_type, c bool) *cPlan {
	words := elem.Size_ / goarch.PtrSize
	if words == 0 || words > cPlanMaxWords || elem.Size_%goarch.PtrSize != 0 {
		return nil
	}
	h := uintptr(unsafe.Pointer(elem)) >> 4
	if c {
		h++
	}
	h ^= h >> 13
	unions := cUnionRefType != nil
	table := (*[cPlanSlots]unsafe.Pointer)(atomic.Loadp(unsafe.Pointer(&cPlans)))
	if table == nil {
		t := (*[cPlanSlots]unsafe.Pointer)(persistentalloc(unsafe.Sizeof(*cPlans), goarch.PtrSize, &memstats.other_sys))
		if !atomic.Casp1((*unsafe.Pointer)(unsafe.Pointer(&cPlans)), nil, unsafe.Pointer(t)) {
			t = (*[cPlanSlots]unsafe.Pointer)(atomic.Loadp(unsafe.Pointer(&cPlans)))
		}
		table = t
	}
	var slot *unsafe.Pointer
	for i := uintptr(0); i < 32; i++ {
		sl := &table[(h+i)%cPlanSlots]
		pl := (*cPlan)(atomic.Loadp(unsafe.Pointer(sl)))
		if pl == nil {
			slot = sl
			break
		}
		if pl.elem == elem && pl.c == c {
			if pl.unions == unions {
				return pl
			}
			slot = sl // made before unions were used: again
			break
		}
	}
	if slot == nil {
		return nil
	}
	pl := (*cPlan)(persistentalloc(unsafe.Sizeof(cPlan{}), goarch.PtrSize, &memstats.other_sys))
	pl.elem, pl.c, pl.unions = elem, c, unions
	pl.nwords = words
	pl.words = (*cPlanWord)(persistentalloc(words*unsafe.Sizeof(cPlanWord{}), 4, &memstats.other_sys))
	pl.cls = (*uint64)(persistentalloc((words+cClassPer-1)/cClassPer*8, 8, &memstats.other_sys))
	mask := getGCMask(elem)
	for k := uintptr(0); k < words; k++ {
		off := k * goarch.PtrSize
		e := pl.word(k)
		e.want = cScalar
		if kind, leaf, in := compatLeaf(elem, off); kind != compatScalar && (compatMaskBit(elem, mask, off) || kind >= compatString) {
			e.want, e.id = cWant(kind, leaf, in, c)
		}
		if class, uid := cUnionID(elem, off); uid != 0 {
			e.want, e.id, e.union = class, uid, true
		}
		*(*uint64)(add(unsafe.Pointer(pl.cls), k/cClassPer*8)) |= uint64(e.want) << (8 * (k % cClassPer))
		if e.want == cTyped || e.union {
			pl.nids++
		}
	}
	if pl.nids != 0 {
		pl.ids = (*cPlanID)(persistentalloc(pl.nids*unsafe.Sizeof(cPlanID{}), 4, &memstats.other_sys))
		n := uintptr(0)
		for k := uintptr(0); k < words; k++ {
			if e := pl.word(k); e.want == cTyped || e.union {
				*(*cPlanID)(add(unsafe.Pointer(pl.ids), n*unsafe.Sizeof(cPlanID{}))) = cPlanID{uint32(k), e.id}
				n++
			}
		}
	}
	old := atomic.Loadp(unsafe.Pointer(slot))
	if old != nil && (*cPlan)(old).elem != elem || !atomic.Casp1(slot, old, unsafe.Pointer(pl)) {
		// Another type's, or this one's that another made meanwhile.
		if o := (*cPlan)(atomic.Loadp(unsafe.Pointer(slot))); o != nil && o.elem == elem && o.c == c && o.unions == unions {
			return o
		}
		return pl // (kept by nothing else: made again next time)
	}
	return pl
}

// cClaimFresh claims the words of a value of plan's type at a, the w'th
// word of s, if nothing claimed any of them and the words that are to
// be pointers hold nothing: what malloc gave, converted for the first
// time, which is most conversions that claim anything. It reports
// whether it did; if not, nothing is changed that cClaim's loop over
// the words does not expect.
//
// It does for all the words what cClaimWord does for each: the ids
// first, then the classes, a uint64 of them at once. Only while the
// collector is not marking, which cannot begin before this is done: a
// word that becomes one it looks at holds nothing, so there is nothing
// to show it.
func cClaimFresh(s *mspan, b *cBits, w, a uintptr, plan *cPlan) bool {
	const word = goarch.PtrSize
	k := plan.elem.Size_ / word
	mp := acquirem()
	if writeBarrier.enabled || mp.cprobe {
		releasem(mp)
		return false
	}
	for i := uintptr(0); i < k; {
		c := min(k-i, cClassPer-(w+i)%cClassPer)
		mask := cClassesOf(c) << ((w + i) % cClassPer * 8)
		if atomic.Load64(b.group((w+i)/cClassPer))&mask != 0 {
			releasem(mp)
			return false
		}
		i += c
	}
	var ids *cBits
	for i := uintptr(0); i < k; i++ {
		e := plan.word(i)
		if e.want < cUntyped && !e.union {
			continue
		}
		if e.want >= cUntyped && *(*uintptr)(unsafe.Pointer(a + i*word)) != 0 {
			releasem(mp)
			return false
		}
		if e.id != 0 {
			if ids == nil {
				if ids = s.cIDsOf(); ids == nil {
					ids = s.newCIDs()
				}
			}
			atomic.Store(ids.word(w+i), e.id)
		}
	}
	for i := uintptr(0); i < k; {
		c := min(k-i, cClassPer-(w+i)%cClassPer)
		shift := (w + i) % cClassPer * 8
		var val uint64
		for j := uintptr(0); j < c; j++ {
			val |= uint64(plan.word(i+j).want) << (shift + 8*j)
		}
		p := b.group((w + i) / cClassPer)
		mask := cClassesOf(c) << shift
		for {
			old := atomic.Load64(p)
			if old&mask != 0 {
				// Another thread claimed a word meanwhile: the
				// rest is cClaim's to compare, word by word.
				// (The ids that were stored are of words whose
				// classes say that nothing claimed them.)
				if cClaimCounting || debug.cclaims != 0 {
					cClaimStats.claims.Add(int64(i))
				}
				releasem(mp)
				return false
			}
			if atomic.Cas64(p, old, old|val) {
				break
			}
		}
		i += c
	}
	if cClaimCounting || debug.cclaims != 0 {
		cClaimStats.claims.Add(int64(k))
	}
	releasem(mp)
	return true
}

// cConvFast is the conversion of a, the address of a pointer of C's
// with none of the bits that say more of it, to a pointer to elem, for
// the two cases that most conversions to a type with pointers are, and
// reports whether it was one of them; if not, nothing was done, and
// checkptrConvC1 goes on.
//
// The words that the value is over, in a small or large object of C's
// that the P remembers (cHeaderOf), are either claimed for just what
// elem has there, the same classes and the same types of pointers: then
// the conversion claims nothing and changes nothing, as each one after
// the first of a pointer to an element of an array of C++'s does. Or
// nothing claimed any of them: then they are claimed at once
// (cClaimFresh), the first conversion of what malloc gave.
//
// A union in it changes nothing of that: the words where elem has a
// union begin and has its UnionRef are claimed for just that, their ids
// compared as those of the pointers are, so cClaim would store nothing;
// and the word at a, if elem has no union there, is not one that says
// where a union begins or has its pointer (cUnionAt). If a is where the
// value of a union value begins, the value is of elem itself: then the
// conversion is of a pointer to the value as what it is, which goes to
// no union and makes no new value (cUnionConv).
func cConvFast(a uintptr, elem *_type, load bool) bool {
	const word = goarch.PtrSize
	if a&(word-1) != 0 || getg().m.cprobe {
		return false
	}
	// (cPlanOf's first look, which finds nearly every plan.)
	var plan *cPlan
	if table := (*[cPlanSlots]unsafe.Pointer)(atomic.Loadp(unsafe.Pointer(&cPlans))); table != nil {
		h := uintptr(unsafe.Pointer(elem))>>4 + 1
		plan = (*cPlan)(atomic.Loadp(unsafe.Pointer(&table[(h^h>>13)%cPlanSlots])))
	}
	if plan == nil || plan.elem != elem || !plan.c || plan.unions != (cUnionRefType != nil) {
		if plan = cPlanOf(elem, true); plan == nil {
			return false
		}
	}
	// (What cHeaderOf says, without the copies of what it looked up.)
	he := cHeaderEntOf(a)
	if he == nil {
		return false
	}
	hbase, hbits, hspan := he.base, he.bits, he.span
	var base, size uintptr
	if he.large {
		base, size = hbase, atomic.Loaduintptr((*uintptr)(unsafe.Pointer(he.sizes)))
	} else {
		i := uintptr(uint64(a-hbase) * uint64(he.divMul) >> 32)
		base, size = hbase+i*he.elemsize, uintptr(*(*uint16)(unsafe.Pointer(he.sizes + i*2)))
	}
	if he.page != a/pageSize {
		// (Another lookup took its place meanwhile.)
		return false
	}
	if a-base > size || elem.Size_ > size-(a-base) {
		return false
	}
	b := (*cBits)(unsafe.Pointer(hbits))
	w, k := (a-hbase)/word, elem.Size_/word
	if a-base == cUnionHeader && cClass(b, w-cUnionHeader/word) == cTyped {
		// The value of a union value, if the object is one: of
		// elem, or the conversion is cUnionConv's.
		ids := (*mspan)(unsafe.Pointer(hspan)).cIDsOf()
		if ids != nil && atomic.Load(ids.word(w-cUnionHeader/word)) == cUnionValueID && (*cUnionHdr)(unsafe.Pointer(base)).typ != elem {
			return false
		}
	}
	s := (*mspan)(unsafe.Pointer(hspan))
	var first uint64
	if goarch.IsAmd64|goarch.IsArm64 != 0 && k >= cClassPer {
		// (As the compiled code loads them: they are bytes.)
		first = *(*uint64)(unsafe.Pointer(hbits + w)) & cClassAll
	} else {
		first = cClassesIn(b, w, min(k, cClassPer))
	}
	if first == 0 {
		// (If a word after these is claimed, cClaimFresh says so.)
		return !load && cClaimFresh(s, b, w, a, plan)
	}
	if first != *plan.cls {
		return false
	}
	for j := uintptr(cClassPer); j < k; j += cClassPer {
		if cClassesIn(b, w+j, min(k-j, cClassPer)) != plan.classes(j/cClassPer) {
			return false
		}
	}
	ids := s.cIDsOf()
	if plan.nids != 0 && ids == nil {
		return false
	}
	for n := uintptr(0); n < plan.nids; n++ {
		e := (*cPlanID)(add(unsafe.Pointer(plan.ids), n*unsafe.Sizeof(cPlanID{})))
		if atomic.Load(ids.word(w+uintptr(e.word))) != e.id {
			return false
		}
	}
	if e := plan.word(0); e.want != cTyped && !e.union && ids != nil && atomic.Load(ids.word(w)) >= cUnionStartID {
		return false
	}
	return true
}

// cConvInside is cConvFast for a, the address of a pointer that has cEnd: a
// variable that was given what the memory did not hold then, and which is
// converted again wherever it is used (internal/c23's Firm), long after the
// memory is what its type says. It is to something in the object that a is
// in, and not to the end of the one before, if a is not where the object
// begins: that is cEndInside's to say.
func cConvInside(a uintptr, elem *_type) bool {
	_, base, size, ok := cHeaderOf(a)
	return ok && a-base-1 < size && cConvFast(a, elem, false)
}

// cClassesIn returns the classes of the n words from the w'th, the
// w'th lowest: n is cClassPer or less.
func cClassesIn(b *cBits, w, n uintptr) uint64 {
	v := atomic.Load64(b.group(w / cClassPer))
	if sh := w % cClassPer; sh != 0 {
		v >>= sh * 8
		if sh+n > cClassPer {
			v |= atomic.Load64(b.group(w/cClassPer+1)) << (64 - sh*8)
		}
	}
	return v & cClassesOf(n)
}
