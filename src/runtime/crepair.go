// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"internal/abi"
	"internal/goarch"
	"internal/runtime/atomic"
	"internal/runtime/sys"
	"internal/stringslite"
	"unsafe"
)

// The repair of the pointers into memory of C's that is claimed again
// (cclaim.go, doc/gd/cc.md).
//
// A claim says what a word of malloc's memory is, and the code that has
// a pointer of a type to it loads and stores through that pointer with
// nothing checked: the conversion that made the pointer was. So when a
// conversion claims words for something that they were not, as an
// allocator of C's does that hands out a block again, every pointer that
// was converted before is wrong for them: one of them would store an
// integer where a pointer is now, or load a pointer of another type.
//
// Those pointers are taken away. The world stops, and every word of the
// program that holds a pointer of a type into the object is looked at:
// the conversion that made it is asked about again (cConvProbeType),
// with the claims as they are now, and a pointer that it would refuse is
// made one that nothing is loaded or stored through (cEnd): it is a
// pointer still, which the program may add to and convert, to what is
// there now. A pointer to anything stays:
// a void *, a char * of C's, an unsafe.Pointer, an intptr_t that is a
// pointer, which are converted before they are used. So does a pointer
// to a part of the object that was not claimed again.
//
// The words are found by their types, since a pointer to anything is to
// stay:
//
//   - in an object of C's, by the claims of its words;
//   - in an object of Go's, by the type that it records, and one that
//     records none loses its pointers into the object;
//   - in the program's data, by the table of its variables (datavar.go);
//   - in the frames of every goroutine, by the tables of their variables
//     (stackvar.go). The compiled code of C keeps a pointer whose
//     conversion was not checked, what malloc returned for a type, as
//     an unsafe.Pointer, which C itself has none of: that is taken
//     away too. A goroutine that was stopped where the compiler has
//     no map has pointers in registers that have no type: what was saved
//     of them is looked at as words, and one that is an address in the
//     object is taken away too.
//
// This costs a look at all of the heap for each conversion that claims
// memory again. A program that does it often runs slowly, and runs.

// cRepairs counts the times that the world was stopped for it.
var cRepairs atomic.Uint64

// cCanRepair reports whether the goroutine that is running may stop the
// world: it is a goroutine of the program's, and holds nothing of the
// runtime's.
func cCanRepair() bool {
	gp := getg()
	mp := gp.m
	return gp == mp.curg && mp.locks == 0 && mp.preemptoff == "" && mp.mallocing == 0 && !mp.cprobe
}

// cRepair takes away the pointers of a type into the object of C's of
// size bytes at base that the claims of its words no longer let be, as
// they are now.
func cRepair(base, size uintptr) {
	gp := getg()
	if debug.crepairs != 0 {
		cRepairSite(gp)
	}
	pc, sp := sys.GetCallerPC(), sys.GetCallerSP()
	stw := stopTheWorldGC(stwCRepair)
	systemstack(func() {
		cRepairWorld(gp, pc, sp, base, base+size)
	})
	// The tables of C++'s that the object holds were of classes
	// that it was: they are asked about again (cvirt.go).
	cVirtTagWords(base, base+size)
	cRepairs.Add(1)
	startTheWorldGC(stw)
}

// cRepairIn reports whether v is a pointer into the object from lo to
// hi, its end with it, that may be used.
//
//go:nosplit
func cRepairIn(v, lo, hi uintptr) bool {
	if v&(cPoison|cEnd) != 0 {
		return false
	}
	v &^= cPtrBits
	return lo <= v && v <= hi
}

// cRepairNext returns the address of the first word from a to top that has
// what may be a pointer into the object from lo to hi, whatever it is said
// to be, or top.
func cRepairNext(a, top, lo, hi uintptr) uintptr {
	n := hi - lo
	for ; a < top; a += goarch.PtrSize {
		if *(*uintptr)(unsafe.Pointer(a))&^cPtrBits-lo <= n {
			return a
		}
	}
	return top
}

// cRepairWord looks at the word at a, which holds a pointer to elem:
// if that is one into the object and elem is no longer what the memory
// is there, the word holds a pointer that nothing is loaded through from
// here on.
// If c is set the pointer is C's.
func cRepairWord(a, lo, hi uintptr, elem *_type, c bool) {
	v := *(*uintptr)(unsafe.Pointer(a))
	if !cRepairIn(v, lo, hi) || elem.Size_ == 0 {
		return
	}
	if elem == cUnionRefType && cUnionRefAt(v&^cPtrBits) {
		// The address of a union's pointer to its value, which
		// internal/c23 has.
		return
	}
	nv := cConvProbeElem(v, elem, c)
	if nv != v {
		*(*uintptr)(unsafe.Pointer(a)) = nv
	}
}

// cRepairDrop makes the word at a, if it holds a pointer into the
// object, hold one that nothing is loaded through: nothing says what it
// is a pointer to.
func cRepairDrop(a, lo, hi uintptr) {
	if v := *(*uintptr)(unsafe.Pointer(a)); cRepairIn(v, lo, hi) && v&cIntTag == 0 {
		*(*uintptr)(unsafe.Pointer(a)) = v&^cPtrBits | cEnd
	}
}

// cRepairLeaf looks at the word at a, which is at offset off of a value
// of type typ. If c is set the value is C's: a pointer to a byte in it
// is a pointer to anything.
func cRepairLeaf(a, lo, hi uintptr, typ *_type, off uintptr, c bool) {
	if !cRepairIn(*(*uintptr)(unsafe.Pointer(a)), lo, hi) {
		return
	}
	switch k, leaf, in := compatLeaf(typ, off); k {
	case compatPtr:
		if c && compatBytePtr(leaf) {
			return
		}
		cRepairWord(a, lo, hi, (*ptrtype)(unsafe.Pointer(leaf)).Elem, c)
	case compatSlice:
		if in == 0 {
			cRepairWord(a, lo, hi, (*slicetype)(unsafe.Pointer(leaf)).Elem, false)
		}
	case compatString:
		// The bytes of a string of Go's are no part of a pointer.
		if in == 0 && cByteOver(*(*uintptr)(unsafe.Pointer(a))&^cPtrBits, 1) {
			cRepairDrop(a, lo, hi)
		}
	case compatUnsafe, compatCap, compatScalar:
		// A pointer to anything, which is converted before it is
		// used.
	default:
		// A func, a map, a chan, what an interface holds: none of
		// them is in an object of C's.
		cRepairDrop(a, lo, hi)
	}
}

// cRepairTyped looks at the pointers of the value of type typ at base.
func cRepairTyped(base, lo, hi uintptr, typ *_type, c bool) {
	const word = goarch.PtrSize
	if typ == nil || !typ.Pointers() {
		return
	}
	mask := getGCMask(typ)
	for off := uintptr(0); off < typ.PtrBytes; off += word {
		if compatMaskBit(typ, mask, off) {
			cRepairLeaf(base+off, lo, hi, typ, off, c)
		}
	}
}

// cRepairWorld is cRepair with the world stopped, on the system stack:
// cur is the goroutine that asked, which goes on at pc and sp.
//
//go:systemstack
func cRepairWorld(cur *g, pc, sp, lo, hi uintptr) {
	const word = goarch.PtrSize
	// (A pointer of a type is to words that its conversion claimed:
	// one that is to a word that nothing claims now, which bytes were
	// stored in, is asked about as one to any other.)
	mp := getg().m
	mp.cprobeStrict = true
	defer func() { mp.cprobeStrict = false }()

	// The heap.
	for _, s := range mheap_.allspans {
		if s.state.get() != mSpanInUse || s.isUserArenaChunk {
			continue
		}
		if s.spanclass.c() {
			b, ids := s.cBitsOf(), s.cIDsOf()
			if b == nil || ids == nil {
				// No word of it is a pointer of a type.
				continue
			}
			for a, top := s.base(), s.limit&^(word-1); a < top; a += word {
				a = cRepairNext(a, top, lo, hi)
				if a >= top {
					break
				}
				i, w := s.objIndex(a), (a-s.base())/word
				if i >= uintptr(s.nelems) || s.isFree(i) || a >= s.base()+i*s.elemsize+alignUp(s.cSizeOf(i), word) || cClass(b, w) != cTyped {
					continue
				}
				if id := atomic.Load(ids.word(w)); id != 0 && id < cGoID {
					t := cTypeOf(id)
					if t.Kind() != abi.Pointer {
						continue
					}
					// (A word is only claimed for a
					// pointer to a byte by Go.)
					cRepairWord(a, lo, hi, (*ptrtype)(unsafe.Pointer(t)).Elem, !compatBytePtr(t))
				}
			}
			continue
		}
		if s.spanclass.noscan() {
			continue
		}
		for next, top := s.base(), s.limit&^(word-1); next < top; {
			next = cRepairNext(next, top, lo, hi)
			if next >= top {
				break
			}
			i := s.objIndex(next)
			if i >= uintptr(s.nelems) {
				break
			}
			base := s.base() + i*s.elemsize
			limit := base + s.elemsize
			next = limit
			if s.isFree(i) || base == uintptr(unsafe.Pointer(cCopied.t.Load())) {
				// (What is kept there is asked about when it
				// is used.)
				continue
			}
			typ, tbase := checkptrObjectType(s, base)
			c := cObjectIsC(typ)
			tp := s.typePointersOfUnchecked(base)
			for {
				var a uintptr
				if tp, a = tp.next(limit); a == 0 {
					break
				}
				if typ == nil || a < tbase {
					cRepairDrop(a, lo, hi)
					continue
				}
				cRepairLeaf(a, lo, hi, typ, (a-tbase)%typ.Size_, c)
			}
		}
	}

	// The program's data.
	for datap := &firstmoduledata; datap != nil; datap = datap.next {
		if datap.datavars == 0 || datap.bad {
			continue
		}
		starts := (*[dataVarSects + 1]uint32)(unsafe.Pointer(datap.datavars))
		entries := datap.datavars + unsafe.Sizeof(*starts) + unsafe.Sizeof([dataVarSects]uint32{})
		sects := [dataVarSects]uintptr{
			dataVarRodata:    0, // (nothing is stored there)
			dataVarRelro:     0,
			dataVarNoptrdata: 0,
			dataVarData:      datap.data,
			dataVarBss:       datap.bss,
			dataVarNoptrbss:  0,
		}
		for i, start := range sects {
			if start == 0 {
				continue
			}
			for j := uintptr(starts[i]); j < uintptr(starts[i+1]); j++ {
				if e := dataVarEntryAt(entries, j); e.x&dataVarNoType == 0 {
					cRepairTyped(start+uintptr(e.off), lo, hi, (*_type)(unsafe.Pointer(datap.types+uintptr(e.x))), true)
				}
			}
		}
	}

	// The stacks.
	forEachGRace(func(gp *g) {
		if st := readgstatus(gp) &^ _Gscan; st == _Gdead || st == _Gidle || gp.stack.lo == 0 {
			return
		}
		var u unwinder
		if gp == cur {
			u.initAt(pc, sp, 0, gp, unwindSilentErrors)
		} else {
			u.init(gp, unwindSilentErrors)
		}
		for ; u.valid(); u.next() {
			frame := &u.frame
			if frame.fn.funcID == abi.FuncID_asyncPreempt || frame.fn.funcID == abi.FuncID_debugCallV2 {
				// What was in registers, which has no type.
				for a := alignUp(frame.sp, word); a+word <= frame.fp; a += word {
					cRepairDrop(a, lo, hi)
				}
				continue
			}
			p := funcdata(frame.fn, abi.FUNCDATA_StackVars)
			if p == nil {
				continue
			}
			n := *(*uint32)(p)
			c := n&stackVarsC != 0
			recs := unsafe.Slice((*stackVarRecord)(add(p, 4)), int(n&^stackVarsC))
			for k := range recs {
				r := &recs[k]
				ref := frame.varp
				if r.off >= 0 {
					ref = frame.argp
				}
				if ref == 0 {
					continue
				}
				a := uintptr(int64(ref) + int64(r.off))
				t := (*_type)(unsafe.Pointer(frame.fn.datap.types + uintptr(r.typ)))
				if c && t.Kind() == abi.UnsafePointer {
					// What the compiled code of C kept of a
					// pointer that it uses as one of a type: a
					// conversion that was not checked made it
					// (malloc's result, a union's value), and
					// the type went with the copy. C's own
					// pointer to anything is a *c23.Void.
					cRepairDrop(a, lo, hi)
					continue
				}
				cRepairTyped(a, lo, hi, t, c)
			}
		}
	})
}

// GODEBUG=crepairs=n: where the repairs come from. Each is counted by its
// place, the first function of its stack that is the program's (not the
// runtime's or internal/c23's), with what the word was and what it was
// claimed as by which conversion, and the n places with the most are
// printed when the program exits: the places to make memory anew in, or
// to type as it is used, so that it is not claimed again.

const cRepairSiteMax = 1024

type cRepairSiteEntry struct {
	key   uintptr
	count uint64
	why   [2]uint32
	elem  *_type
	stack [12]uintptr
}

var cRepairSites struct {
	lock    mutex
	n       int
	entries [cRepairSiteMax]cRepairSiteEntry
}

// cRepairSite counts the repair that gp is about to make.
func cRepairSite(gp *g) {
	mp := gp.m
	why, elem := mp.cRepairWhy, mp.cRepairElem
	mp.cRepairWhy, mp.cRepairElem = [2]uint32{}, nil
	var pcs [12]uintptr
	n := callers(2, pcs[:])
	key := uintptr(0)
	for _, pc := range pcs[:n] {
		f := findfunc(pc)
		if !f.valid() {
			continue
		}
		if cRepairOwn(funcname(f)) {
			continue
		}
		key = pc
		break
	}
	st := &cRepairSites
	lock(&st.lock)
	for i := 0; i < st.n; i++ {
		if e := &st.entries[i]; e.key == key {
			e.count++
			unlock(&st.lock)
			return
		}
	}
	if st.n < cRepairSiteMax {
		e := &st.entries[st.n]
		e.key, e.count, e.why, e.elem = key, 1, why, elem
		copy(e.stack[:], pcs[:n])
		st.n++
	}
	unlock(&st.lock)
}

// cRepairReport prints the places that repairs were made from most often.
func cRepairReport() {
	if debug.crepairs == 0 {
		return
	}
	st := &cRepairSites
	lock(&st.lock)
	defer unlock(&st.lock)
	print("c repairs: ", cRepairs.Load(), " in all, from ", st.n, " places\n")
	done := make([]bool, st.n)
	for k := 0; k < int(debug.crepairs) && k < st.n; k++ {
		best := -1
		for i := 0; i < st.n; i++ {
			if !done[i] && (best < 0 || st.entries[i].count > st.entries[best].count) {
				best = i
			}
		}
		done[best] = true
		e := &st.entries[best]
		print("\n", e.count, " repairs: ", cIDName(e.why[0]), " claimed as ", cIDName(e.why[1]))
		if e.elem != nil {
			print(", by a conversion to *", toRType(e.elem).string())
		}
		print("\n")
		n := 0
		for n < len(e.stack) && e.stack[n] != 0 {
			n++
		}
		frames := CallersFrames(e.stack[:n])
		seen := false
		for {
			fr, more := frames.Next()
			if !seen && !cRepairOwn(fr.Function) {
				seen = true // the place, and what called it
			}
			if seen && fr.Function != "" {
				print("    ", fr.Function, "\n\t", fr.File, ":", fr.Line, "\n")
			}
			if !more {
				break
			}
		}
	}
}

// cRepairOwn reports whether the function name is the runtime's or the C
// library's, which is no place of the program's.
func cRepairOwn(name string) bool {
	return stringslite.HasPrefix(name, "runtime.") || stringslite.HasPrefix(name, "internal/c23") || stringslite.HasPrefix(name, "internal/runtime")
}

// cIDName is the name of what the id of a word stands for.
func cIDName(id uint32) string {
	switch {
	case id == 0:
		return "nothing typed"
	case id >= cUnionStartID:
		return "a union's value"
	case id == cCapID:
		return "an intptr_t"
	}
	_, t, _ := cLeafOf(id)
	if t == nil {
		return "?"
	}
	return toRType(t).string()
}
