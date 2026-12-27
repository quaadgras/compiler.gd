// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The translation is 1:1 (doc/gd/cc.md): C's objects are Go variables of
// the types that mirror them, a C pointer is Go's (*T, or *c23.Void for
// void *, for a pointer to a function and for one to a type that is not
// complete), and a load or a store is Go's. What is checked is what the
// compiler checks of unsafe.Pointer (doc/gd/unsafe.md), at the
// conversions and the arithmetic, which is where this generates unsafe.
//
// An lvalue is an addressable Go expression (lval.x). The value of a
// struct or an array is the pointer to it, and a struct is passed by the
// pointer to it and returned in memory the caller gives.
//
// What Go has no variable for is reached by its address instead (lval.addr,
// a *c23.Void, and internal/c23's loads and stores): a bit-field, an
// _Atomic object, a long double or a _Complex in memory, and what va_arg
// reads. toOld and fromOld convert a value between the two, where every
// pointer of the second is a *c23.Void.

// voidPtr is the Go type of a void *, and of any pointer where the
// library, or a call through a pointer to a function, does not say what
// it points to.
const voidPtr = "*c23.Void"

// vptr is the pointer p, of C type t, as a *c23.Void.
func (g *gen) vptr(p string, t *ctype) string { return g.retype(p, g.gt(t), voidPtr) }

// gt is the Go type of a C value of type t.
func (g *gen) gt(t *ctype) string {
	switch t.kind {
	case kStruct, kArray:
		return "*" + g.mirror(t)
	case kPtr, kNullptr:
		return g.mirror(t)
	}
	return goType(t)
}

// zero is the Go expression of t's zero value.
func (g *gen) zero(t *ctype) string {
	switch t.kind {
	case kPtr, kNullptr, kStruct, kArray:
		return g.nilOf(t)
	}
	return zeroOf(t)
}

// nilOf is a null pointer of t's Go type: typed, for where Go would not
// know nil's type.
func (g *gen) nilOf(t *ctype) string {
	return "(" + g.gt(t) + ")(nil)"
}

func isNil(x string) bool { return x == "nil" || strings.HasSuffix(x, ")(nil)") }

// taddr is the address of the addressable expression x.
func taddr(x string) string {
	if strings.HasPrefix(x, "(*") && strings.HasSuffix(x, ")") && balanced(x[2:len(x)-1]) {
		return x[2 : len(x)-1]
	}
	return "&" + x
}

// tderef is what the pointer p points to, as an addressable expression.
func tderef(p string) string {
	if strings.HasPrefix(p, "&") {
		return p[1:]
	}
	return "(*" + p + ")"
}

// star is what the pointer p points to, as a value: x for &x.
func star(p string) string {
	if strings.HasPrefix(p, "&") && balanced(p[1:]) && !strings.ContainsAny(p[1:], " ") {
		return p[1:]
	}
	return "*" + p
}

// balanced reports whether s's parentheses and brackets match, with
// none closed before it is opened.
func balanced(s string) bool {
	depth := 0
	for _, c := range s {
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

// simpleLvalue reports whether x can be evaluated twice: names and
// fields of them.
func simpleLvalue(x string) bool {
	for _, c := range x {
		if !(c == '_' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// tlv is e, an lvalue: an addressable Go expression. For forAddr the
// expression's address is what is wanted, which may be one past an
// array's end: no index that Go checks is used.
func (g *gen) tlv(e expr, forAddr bool) lval {
	l := g.tlv1(e, forAddr)
	if l.x == "" {
		return l // at an unsafe.Pointer (a bit-field)
	}
	if l.t.q&qAtomic != 0 && !forAddr && (l.t.isScalar() || l.t.kind == kStruct) {
		// _Atomic: through its address, by internal/c23's functions.
		return lval{addr: g.vptr(taddr(l.x), ptrTo(l.t)), t: l.t}
	}
	l.addr = taddr(l.x)
	return l
}

// memValue reports whether a value of type t is another Go type in
// memory than in a Go variable (long double, _Complex, intptr_t): it is
// loaded and stored through its address.
func memValue(t *ctype) bool {
	return t.kind == kLDouble || t.kind == kComplex || t.isCap()
}

// fromOld is v, a value that the code shared with the older translation
// made, where every pointer is an unsafe.Pointer, as the 1:1
// translation has a value of type t.
func (g *gen) fromOld(v string, t *ctype) string {
	if v != "" && (t.isPtr() || t.kind == kNullptr || t.kind == kStruct || t.kind == kArray) {
		return g.retype(v, voidPtr, g.gt(t))
	}
	return v
}

// toOld is the reverse of fromOld.
func (g *gen) toOld(v string, t *ctype) string {
	if t.isPtr() || t.kind == kNullptr || t.kind == kStruct || t.kind == kArray {
		return g.vptr(v, t)
	}
	return v
}

// orv is e's value for the code shared with the older translation.
func (g *gen) orv(e expr) string { return g.toOld(g.rv(e), e.ty()) }

func (g *gen) tlv1(e expr, forAddr bool) lval {
	// (What is evaluated on the way is no part of the lvalue.)
	firmTo := g.firmTo
	g.firmTo = 0
	defer func() { g.firmTo = firmTo }()
	switch e := e.(type) {
	case *varRef:
		s := e.sym
		if s.kind != symVar {
			g.errorf(e.p, "%s is not an object", s.name)
		}
		if s.global {
			if s == g.tlsSelf {
				return lval{x: "(*p)", t: s.t}
			}
			if s.tls {
				// The calling thread's.
				return lval{x: fmt.Sprintf("(*c23.TLSGet[%s](%s))", g.mirror(s.t), g.globalName(s)), t: s.t}
			}
			return lval{x: g.tglobal(s), t: s.t}
		}
		if s.t.isVLA() || overAligned(s) {
			// The Go variable is the pointer to its object.
			return lval{x: g.held(g.localName(s), s.t), t: s.t}
		}
		return lval{x: g.object(s), t: s.t}
	case *deref:
		if x, ok := g.tindex(e, forAddr); ok {
			return lval{x: x, t: e.t}
		}
		p := g.rv(e.x)
		g.firmTo = firmTo
		p = g.firm(e.x, p)
		g.firmTo = 0
		if want := "*" + g.mirror(e.t); g.gt(e.x.ty()) != want {
			// A pointer whose Go type does not say what it points to.
			p = fmt.Sprintf("(%s)(%s)", want, g.unsafePtr(p, e.x.ty()))
		}
		return lval{x: tderef(p), t: e.t}
	case *member:
		xt := e.x.ty()
		g.mirror(xt) // its record's fields are named
		if x, ok := g.viewField(e); ok {
			return lval{x: x, t: e.t}
		}
		if xt.rec.view && isLvalue(e.x) && e.f.bits < 0 {
			return lval{x: g.viewMember(e, firmTo), t: e.t}
		}
		if q := punnedStruct(e); q != nil {
			// ((T *)q)->f, q a pointer to another struct in which f
			// lies: a common initial sequence (FreeType's
			// AF_LATIN_CONSTANT on CJK metrics, which are smaller than
			// Latin's). The field at its offset from q, so that only it,
			// not all of T, has to be in q's object.
			p := g.unsafePtr(g.rv(q), q.ty())
			if e.f.off != 0 {
				p = fmt.Sprintf("unsafe.Add(%s, %d)", p, e.f.off)
			}
			return lval{x: fmt.Sprintf("(*(*%s)(%s))", g.mirror(e.t), p), t: e.t}
		}
		var base string
		if isLvalue(e.x) {
			n := e.t.sizeof()
			switch {
			case e.f.bits >= 0:
				n = 8
			case firmTo > 0:
				n = firmTo
			}
			base = g.tlvIn(e.x, e.f.off+n, forAddr).x
		} else {
			base = tderef(g.rv(e.x))
		}
		if e.f.bits >= 0 {
			// In a unit of its type's size at its offset: internal/c23's
			// loads and stores, through an unsafe.Pointer.
			return lval{addr: addOff(g.vptr(taddr(base), ptrTo(xt)), e.f.off), t: e.t, f: e.f}
		}
		if r := xt.rec; !r.bytes {
			for i, f := range r.fields {
				if f == e.f && !zeroTail(r, i) {
					if strings.HasPrefix(base, "(*") && strings.HasSuffix(base, ")") && balanced(base[2:len(base)-1]) && isSimple(base[2:len(base)-1]) {
						base = base[2 : len(base)-1] // p.f is (*p).f
					}
					return lval{x: base + "." + g.fieldName(f, i), t: e.t}
				}
			}
		}
		if xt.rec.uptr && hasPointers(e.t) {
			// A union's member that has a pointer: in the union's
			// interface value.
			l := lval{x: g.unionHeld(base, e.t), t: e.t}
			if unionPtrPun(xt.rec, e.f) && punBase(base) {
				l.ubase = base
			}
			return l
		}
		if r := xt.rec; r.uptr && e.f.off == 0 && (e.t.isArith() || e.t.isVector()) && !e.t.isCap() && e.t.q&qAtomic == 0 && e.t.sizeof() > 0 && e.t.sizeof() <= r.ubytes && e.t.alignof() <= 8 {
			// A number in the bytes of a union that keeps its pointers
			// apart: nothing is to be checked of it, or of a pointer to
			// it.
			l := lval{x: fmt.Sprintf("(*c23.RPtr[%s](&%s.b))", g.mirror(e.t), base), t: e.t}
			if unionPtrPun(r, e.f) && punBase(base) {
				l.ubase = base
			}
			return l
		}
		// A union's member, or one of a record Go sees as bytes: at its
		// offset.
		if e.f.off == 0 {
			l := lval{x: fmt.Sprintf("(*(*%s)(unsafe.Pointer(%s)))", g.mirror(e.t), taddr(base)), t: e.t}
			if unionPtrPun(xt.rec, e.f) && punBase(base) {
				l.ubase = base
			}
			return l
		}
		return lval{x: fmt.Sprintf("(*(*%s)(unsafe.Add(unsafe.Pointer(%s), %d)))", g.mirror(e.t), taddr(base), e.f.off), t: e.t}
	case *compoundLit:
		return lval{x: g.tcompound(e), t: e.t}
	case *strLit:
		if q, ok := cString(e); ok {
			// The Go constant itself, read-only as C's literal is.
			return lval{x: fmt.Sprintf("(*(*%s)(unsafe.Pointer(c23.String(%s))))", g.mirror(e.t), q), t: e.t}
		}
		return lval{x: g.tstr(e), t: e.t}
	case *retSlot:
		return lval{x: "(*sret)", t: e.t}
	}
	if k := e.ty().kind; k == kStruct || k == kArray {
		return lval{x: tderef(g.rv(e)), t: e.ty()}
	}
	g.errorf(e.at(), "internal error: %T is not an lvalue", e)
	return lval{}
}

// punBase reports whether base, the Go expression of a union, may be
// written again where a store to its member also says what the union
// holds (tstore): a variable, a member of one, or what a pointer
// variable points to, as a union's own constructor has it.
func punBase(base string) bool {
	if simpleLvalue(base) {
		return true
	}
	return strings.HasPrefix(base, "(*") && strings.HasSuffix(base, ")") && isSimple(base[2:len(base)-1])
}

// tindex is a[i], the dereference e of an array lvalue's element's
// address, as Go's index expression: checked by Go, with no unsafe.
func (g *gen) tindex(e *deref, forAddr bool) (string, bool) {
	if forAddr {
		return "", false
	}
	b, ok := e.x.(*binary)
	if !ok || b.op != "+" {
		return "", false
	}
	d, ok := b.x.(*decay)
	if !ok || !b.y.ty().isInteger() {
		return "", false
	}
	at := d.x.ty()
	if at.kind != kArray || at.n <= 0 || at.isVLA() || !isLvalue(d.x) || g.mirror(at.elem) != g.mirror(e.t) {
		return "", false
	}
	if _, isStr := d.x.(*strLit); isStr {
		return "", false
	}
	if m, ok := d.x.(*member); ok && shortStruct(m.x.ty()) && at.sizeof() >= shortMin {
		// The array that the struct may be allocated without all
		// of: left to the arithmetic, which is checked.
		return "", false
	}
	if m, ok := d.x.(*member); ok && at.n == 1 {
		if _, isConst := b.y.(*intConst); !isConst && m.x.ty().kind == kStruct && lastMember(m.x.ty().rec, m.f) {
			// The last member, an array of one, is as many as the
			// object was allocated for: an array of unknown length,
			// before C had those.
			return "", false
		}
	}
	a := g.tlv(d.x, false).x
	if c, ok := b.y.(*intConst); ok {
		if c.v < 0 || c.v >= at.n {
			return "", false // not an element: left to the arithmetic
		}
		return fmt.Sprintf("%s[%d]", a, c.v), true
	}
	return fmt.Sprintf("%s[%s]", a, g.rv(b.y)), true
}

// telem is the address of an element of an array lvalue, e, a pointer to
// the array's first element plus an integer: what Go's own check lets
// through (c23.At), which then asks the runtime nothing of the element.
func (g *gen) telem(e *binary) (string, bool) {
	if e.op != "+" || !e.y.ty().isInteger() {
		return "", false
	}
	pt := e.x.ty()
	el := &deref{node{pt.elem, e.p}, e}
	x, ok := g.tindex(el, false)
	if !ok || g.gt(pt) != "*"+g.mirror(pt.elem) {
		return "", false
	}
	if _, ok := e.y.(*intConst); ok {
		return "&" + x, true
	}
	// (x is a[i].)
	i := strings.LastIndex(x, "]")
	depth := 0
	for k := i; k >= 0; k-- {
		switch x[k] {
		case ']':
			depth++
		case '[':
			depth--
		}
		if depth == 0 {
			return fmt.Sprintf("c23.At(%s[:], int(%s))", x[:k], x[k+1:i]), true
		}
	}
	return "", false
}

// lastMember reports whether f is the last member of r.
func lastMember(r *record, f *field) bool {
	for i := len(r.fields) - 1; i >= 0; i-- {
		if r.fields[i].bits >= 0 {
			return false
		}
		return r.fields[i] == f
	}
	return false
}

// tglobal is the Go variable of the object with linkage s.
func (g *gen) tglobal(s *symbol) string {
	if v, lib := libcVars[s.name]; lib && s.storage == sExtern && !s.defined {
		// The library's object, where the library keeps it.
		return fmt.Sprintf("(*(*%s)(unsafe.Pointer(%s())))", g.mirror(s.t), g.libcFunc(v))
	}
	def := s
	if d := g.ext[s.name]; s.linkage == 'e' && d != nil {
		def = d
	}
	if g.refs != nil {
		g.refs[def] = true
	}
	if def.allocSize > def.t.sizeof() || overAligned(def) {
		return g.held(g.globalName(s), s.t)
	}
	if align16(def) {
		return g.globalName(s) + ".V"
	}
	return g.globalName(s)
}

// held is the object of type t that the Go variable n is the pointer
// to: one that no Go variable can be.
func (g *gen) held(n string, t *ctype) string {
	return fmt.Sprintf("(*(*%s)(unsafe.Pointer(%s)))", g.mirror(t), n)
}

// overAligned reports whether the object s is aligned more than Go
// aligns a variable, as the program asked: it is allocated
// (c23.MallocAligned), and its Go variable is the pointer to it.
// (One of a class with pointers is not: its Go variable, which says where
// they are, is worth more than its address.)
func overAligned(s *symbol) bool {
	if align16(s) {
		return false // c23.A16
	}
	if s.t.kind == kStruct && s.t.rec.complete && !s.t.rec.union && hasPointers(s.t) {
		return false
	}
	return s.kind == symVar && s.t.align > 8 || s.t.alignof() > 16 || storageArray(s)
}

// align16 reports whether the object s is aligned to 16 bytes, as the
// program asked, in a Go variable: of the data, a c23.A16, whose V is the
// object (Go aligns a slice, which is two words, to 16 bytes, but not on
// the stack); of a function, a c23.Slot16, which has 8 bytes more, and
// the Go variable of the object's name is the pointer to the object in
// it.
func align16(s *symbol) bool {
	t := s.t
	return s.kind == symVar && t.align > 8 && t.alignof() == 16 && !t.isVLA() && t.isComplete() && t.sizeof() > 0 && !s.tls &&
		s.allocSize <= t.sizeof() && !target.ilp32() && t.q&qAtomic == 0 && !hasPointers(t) && !storageArray(s)
}

// object is the Go expression of the local object s.
func (g *gen) object(s *symbol) string {
	if align16(s) {
		return "(*" + g.localName(s) + ")"
	}
	return g.localName(s)
}

// storageArray reports whether the object s is an array of bytes that
// is declared with an alignment, of a pointer's or more: memory that the
// program keeps objects of other types in, as
//
//	alignas(T) unsigned char buf[sizeof(T) * 4];
//	T *p = new (buf) T;
//
// does. An array of bytes of Go's holds no pointer that the collector
// sees, so such an array is in C's memory, where a word is what it is
// claimed for (runtime/cclaim.go), and its Go variable is the pointer to
// it, as an over-aligned object's is.
func storageArray(s *symbol) bool {
	t := s.t
	if t.kind == kStruct && t.rec.complete && !t.rec.union && len(t.rec.fields) == 1 && t.rec.align >= target.ptrSize {
		// A struct with such an array as its only member is one too.
		f := t.rec.fields[0]
		if f.bits < 0 && f.t.kind == kArray && f.t.store == nil && f.t.alignofNatural() < target.ptrSize {
			c := *f.t
			c.align = t.rec.align
			t = &c
		}
	}
	if s.kind != symVar || t.kind != kArray || t.isVLA() || t.align < target.ptrSize && !saveArray(s) {
		return false
	}
	for t.kind == kArray {
		t = t.elem
	}
	return t.isInteger() && t.sizeof() == 1
}

// saveArray reports whether the local array s is one that memcpy copies to
// and from, as a function has it that saves an object's bytes and puts
// them back: SQLite's parser, which keeps half of a struct so while it
// runs another. What it saves may have pointers, which are pointers again
// where they are put back, so it is memory as storageArray's is.
func saveArray(s *symbol) bool {
	return s.copied == 3 && !s.global && !s.isParam && s.init == nil && s.t.isComplete() && s.t.sizeof() >= 2*target.ptrSize && target.ptrSize == 8
}

// allocAligned is the allocation of the over-aligned object s.
func allocAligned(s *symbol) string {
	return fmt.Sprintf("c23.MallocAligned(%d, %d)", max(s.t.alignof(), target.ptrSize), max(s.t.sizeof(), 1))
}

// unsafePtr is the pointer p, of C type t, as an unsafe.Pointer.
func (g *gen) unsafePtr(p string, t *ctype) string {
	if isNil(p) {
		return "unsafe.Pointer(nil)"
	}
	return "unsafe.Pointer(" + p + ")"
}

// tbind makes l's expression one that can be evaluated twice.
func (g *gen) tbind(l *lval) {
	if simpleLvalue(l.x) {
		return
	}
	t := g.tmp("*" + g.mirror(l.t))
	g.p("%s = %s", t, taddr(l.x))
	l.x = "(*" + t + ")"
	l.addr = t
}

// shortMin is the runtime's cShortMin: the size from which the array
// that a struct ends with may be one that the struct is allocated
// without all of.
const shortMin = 64 << 10

// shortStruct reports whether t is a struct that ends with such an
// array: a pointer to one may be to less than the type has. The array's
// elements are not indexed as Go's (tindex), and a value of the struct
// is whole where it is copied (wholeValue).
func shortStruct(t *ctype) bool {
	if t == nil || t.kind != kStruct || t.rec == nil || t.rec.union || len(t.rec.fields) == 0 {
		return false
	}
	if t.rec.cls != nil && t.rec.cls.userCtor {
		// A class that is constructed is allocated whole (Jolt's
		// StaticArray of 32 manifolds, 70 KB, whose begin and end
		// were runtime calls).
		return false
	}
	f := t.rec.fields[len(t.rec.fields)-1]
	return f.t.kind == kArray && f.bits < 0 && f.t.n > 0 && f.t.sizeof() >= shortMin
}

// shortConv is addr, a pointer of Go type to, to what the lvalue l of the
// expression e is: if that is the array that a struct may be allocated
// without all of, and not a variable's, converted with the check of a
// conversion, since the pointer to the struct says nothing of the array's
// words, and the struct's object need not have the first of them.
func (g *gen) shortConv(e expr, l lval, addr, to string) string {
	m, ok := e.(*member)
	if !ok || l.t.kind != kArray || !shortStruct(m.x.ty()) || l.t.sizeof() < shortMin || !strings.HasPrefix(to, "*") {
		return addr
	}
	x := m.x
	for {
		in, ok := x.(*member)
		if !ok {
			break
		}
		x = in.x
	}
	if v, ok := x.(*varRef); ok && !v.sym.t.isRef() {
		return addr
	}
	return fmt.Sprintf("c23.ConvHard[%s](unsafe.Pointer(%s))", to[1:], addr)
}

// wholeValue is the check before the value of the lvalue l is copied:
// if it is a struct that may be allocated short, and no variable, all of
// it is in its object.
func (g *gen) wholeValue(l *lval) {
	if !shortStruct(l.t) || simpleLvalue(l.x) {
		return
	}
	g.tbind(l)
	g.p("c23.Whole(unsafe.Pointer(%s), %d)", taddr(l.x), l.t.sizeof())
}

func (g *gen) tload(l lval) string {
	switch {
	case l.t.kind == kStruct || l.t.kind == kArray:
		g.wholeValue(&l)
		return taddr(l.x)
	case memValue(l.t):
		return loadCode(g.vptr(taddr(l.x), ptrTo(l.t)), l.t)
	}
	return l.x
}

// unionPtrPun reports whether f, a member of the union r whose pointers
// are in an object of their own (types.go's unionPtr), is a pointer
// where another member is an integer of a pointer's size, or that
// integer:
//
//	union { uint64_t object; CallableCustom *custom; };
//
// C reads the pointer's address in the integer after it stored the
// pointer, and no pointer after it stored the integer (Godot's Callable
// is null if object is 0, and has a custom if custom is not null). The
// union's bytes hold the integer and its pointer holds the other. So a
// pointer that is stored in the member has its address stored in the
// bytes too (c23.UnionAddr): what the integer is read as, an integer
// there, which no pointer is made of. And when the integer is stored
// the union holds no pointer from then on.
func unionPtrPun(r *record, f *field) bool {
	if !r.uptr || !r.union || f.off != 0 || f.bits >= 0 || r.ubytes < target.ptrSize {
		return false
	}
	word := func(m *field) bool {
		return m.off == 0 && m.bits < 0 && m.t.isInteger() && m.t.kind != kBool && m.t.sizeof() == target.ptrSize
	}
	for _, m := range r.fields {
		if m != f && (f.t.isPtr() && word(m) || word(f) && m.off == 0 && m.t.isPtr()) {
			return true
		}
	}
	return false
}

func (g *gen) tstore(l lval, v string, c expr) {
	switch {
	case l.t.kind == kStruct || l.t.kind == kArray:
		if v != taddr(l.x) {
			g.wholeValue(&l)
			g.p("%s = %s", l.x, star(v))
			if hasUnionPtr(l.t) {
				g.tbind(&l)
				g.unionClones(l.x, l.t)
			}
		}
		return
	case memValue(l.t):
		g.store(g.vptr(taddr(l.x), ptrTo(l.t)), l.t, v, c)
		return
	}
	if k, ok := c.(*intConst); ok && !l.t.isPtr() && l.t.kind != kNullptr {
		v = constLit(l.t, k.v)
	}
	g.p("%s = %s", l.x, v)
	switch {
	case l.ubase != "" && l.t.isPtr():
		g.p("c23.UnionAddr(unsafe.Pointer(&%s), unsafe.Pointer(%s))", l.ubase, l.x)
	case l.ubase != "":
		g.p("%s.p = nil", l.ubase) // the union holds the integer now
	}
}

// trv is e's value, if the 1:1 translation has its own for it.
func (g *gen) trv(e expr) (string, bool) {
	switch e := e.(type) {
	case *intConst:
		if e.t.isPtr() || e.t.kind == kNullptr {
			if e.v == 0 {
				return g.nilOf(e.t), true
			}
			return g.retype(fmt.Sprintf("c23.FromInt(%d)", uint64(e.v)&(1<<(8*target.ptrSize)-1)), voidPtr, g.gt(e.t)), true
		}
	case *strLit:
		return taddr(g.tlv(e, true).x), true
	case *varRef:
		if e.sym.kind == symFunc {
			return g.tfuncPtr(e.sym), true
		}
		if in := e.sym.init; g.refs != nil && e.sym.global && in != nil && in.scalar != nil && e.sym.t.q&qConst != 0 && e.sym.t.isPtr() && staticInit(in.scalar) && sameType(in.scalar.ty().unqual(), e.sym.t.unqual()) {
			// In an object's declaration, a constant pointer is what
			// it was initialized with (const char *const a = "a";
			// const char *const l[] = {a};).
			return g.rv(in.scalar), true
		}
		g.refLoad = true
		if g.softPtr(e) {
			return "c23.Firm(" + g.load(g.tlv(e, false)) + ")", true
		}
		return g.load(g.tlv(e, false)), true
	case *deref, *member, *compoundLit:
		g.refLoad = true
		return g.load(g.tlv(e, false)), true
	case *decay:
		if e.x.ty().kind == kFunc {
			if v, ok := e.x.(*varRef); ok {
				return g.tfuncPtr(v.sym), true
			}
			return g.rv(e.x), true
		}
		if lit, ok := e.x.(*strLit); ok {
			if q, ok := cString(lit); ok {
				if g.refs != nil {
					// In an object's declaration (staticInit): the
					// address of an array, which is data, where a
					// call would be code that runs as the program
					// starts.
					return g.retype("&"+g.cstrVar(lit)+"[0]", "*c23.Char", g.gt(e.t)), true
				}
				return g.retype("c23.String("+q+")", "*c23.Char", g.gt(e.t)), true
			}
		}
		l := g.tlv(e.x, true)
		return g.shortConv(e.x, l, g.tdecay(l, e.t), g.gt(e.t)), true
	case *addrOf:
		if v, ok := e.x.(*varRef); ok && v.sym.kind == symFunc {
			return g.tfuncPtr(v.sym), true
		}
		if isLvalue(e.x) {
			l := g.tlv(e.x, true)
			return g.shortConv(e.x, l, g.retype(taddr(l.x), "*"+g.mirror(l.t), g.gt(e.t)), g.gt(e.t)), true
		}
		return g.rv(e.x), true // a struct value's memory
	case *call:
		return g.fenvCall(e, g.tcall(e)), true
	case *cast:
		return g.tcast(e), true
	case *labelAddr:
		return fmt.Sprintf("c23.LabelAddr(%d)", e.l.id), true
	case *vaOp:
		return g.fromOld(g.vaOp(e), e.ty()), true
	case *builtinCall:
		return g.fromOld(g.builtinCode(e), e.ty()), true
	}
	return "", false
}

// retype is the pointer p, of Go type from, as the Go type to.
func (g *gen) retype(p, from, to string) string {
	switch {
	case from == to:
		return p
	case isNil(p):
		return "(" + to + ")(nil)"
	case to == "unsafe.Pointer":
		return "unsafe.Pointer(" + p + ")"
	case from == "unsafe.Pointer":
		return "(" + to + ")(" + p + ")"
	}
	return "(" + to + ")(unsafe.Pointer(" + p + "))"
}

// tdecay is the pointer to the first element of the array l, of C type
// pt.
func (g *gen) tdecay(l lval, pt *ctype) string {
	want := g.gt(pt)
	if l.t.kind == kArray && l.t.n > 0 && l.t.store == nil && !l.t.isVLA() && want == "*"+g.mirror(l.t.elem) {
		if strings.HasPrefix(l.x, "(*") && strings.HasSuffix(l.x, ")") && balanced(l.x[2:len(l.x)-1]) {
			return "&" + l.x[2:len(l.x)-1] + "[0]" // &p[0] is &(*p)[0]
		}
		return "&" + l.x + "[0]"
	}
	return g.retype(taddr(l.x), "*"+g.mirror(l.t), want)
}

// tconv converts the Go value x of C type from to C type to.
func (g *gen) tconv(x string, from, to *ctype) string {
	fromP := from.isPtr() || from.kind == kNullptr
	toP := to.isPtr() || to.kind == kNullptr
	if from.isCap() || to.isCap() || from.kind == kVaList || to.kind == kVaList {
		return g.fromOld(convertCode(g.toOld(x, from), from, to), to)
	}
	switch {
	case fromP && toP:
		return g.retype(x, g.gt(from), g.gt(to))
	case toP:
		if x == "0" || constConv.MatchString(x) && strings.HasSuffix(x, "(0)") {
			return g.nilOf(to)
		}
		// Through internal/c23: an integer that is no address (a
		// sentinel) is still a pointer C may compare.
		return g.retype(fmt.Sprintf("c23.IntPtr(uintptr(%s))", x), voidPtr, g.gt(to))
	case fromP && to.kind == kBool:
		return fmt.Sprintf("c23.B2U8(%s != nil)", x)
	case fromP && to.isInteger():
		return wrapBits(fmt.Sprintf("%s(uintptr(%s))", goType(to), g.unsafePtr(x, from)), to)
	case to.kind == kStruct || to.kind == kArray:
		return x
	}
	return convertCode(x, from, to)
}

// unionNumberCast is p, a pointer to the bytes of a union that keeps its
// pointers apart (the address of the union, of its first member, or of
// its first byte: Variant's reinterpret_cast of _mem), converted to to, a
// pointer to a number, a vector or a struct of numbers that fits in them: as a pointer to such
// a member of the union is (tlv's c23.RPtr), with nothing to check. The
// conversion was one of the runtime's, and the word where a union begins
// is one that no fast check passes.
func (g *gen) unionNumberCast(p expr, to *ctype) (string, bool) {
	if !to.isPtr() || to.isRef() {
		return "", false
	}
	t := to.elem
	// (Or to a struct of numbers: Godot's Vector3 and Color, which a
	// Variant has in its bytes.)
	plain := t.kind == kStruct && t.isComplete() && t.rec != nil && !t.rec.union && !hasPointers(t)
	if !(t.isArith() || t.isVector() || plain) || t.isCap() || t.q&qAtomic != 0 || t.sizeof() == 0 || t.alignof() > 8 {
		return "", false
	}
	var u expr // the union
	// &u.bytes[0], which is u.bytes + 0, and conversions that only
	// qualify: as u.bytes.
	for changed := true; changed; {
		changed = false
		switch x := p.(type) {
		case *cast:
			if xt := x.x.ty(); xt.isPtr() && !xt.isRef() && x.t.isPtr() && sameType(xt.elem.unqual(), x.t.elem.unqual()) {
				p, changed = x.x, true
			}
		case *binary:
			if c, ok := x.y.(*intConst); ok && x.op == "+" && c.v == 0 && x.x.ty().isPtr() {
				p, changed = x.x, true
			}
		case *addrOf:
			if d, ok := x.x.(*deref); ok {
				p, changed = d.x, true
			}
		}
	}
	switch x := p.(type) {
	case *addrOf:
		u = x.x
		if m, ok := u.(*member); ok && m.f.off == 0 && m.x.ty().kind == kStruct && m.x.ty().rec != nil && m.x.ty().rec.union {
			u = m.x
		}
	case *decay:
		if m, ok := x.x.(*member); ok && m.f.off == 0 {
			u = m.x
		}
	}
	if u == nil || !isLvalue(u) {
		return "", false
	}
	ut := u.ty()
	if ut.kind != kStruct || ut.rec == nil || !ut.rec.union || !ut.rec.uptr || t.sizeof() > ut.rec.ubytes {
		return "", false
	}
	base := g.tlv(u, true).x
	return fmt.Sprintf("c23.RPtr[%s](&%s.b)", g.mirror(t), base), true
}

// firstMember is p, a pointer to a struct or an array that is not null
// (an address), converted to to, a pointer to what the struct's first
// member is, or the array's first element, or theirs: the address of
// that member (C 6.7.2.1: a pointer to a struct, converted, points to
// its first member). It is reached as a member, where the conversion
// was a check of the runtime's, which for a type of more than a few
// words is a call (StaticArray's begin, a reinterpret_cast of its
// storage).
func (g *gen) firstMember(p expr, to *ctype) (expr, bool) {
	from := p.ty()
	if !from.isPtr() || from.isRef() || !to.isPtr() || to.isRef() || from.elem.kind == kVoid || to.elem.kind == kVoid || to.elem.kind == kFunc {
		return nil, false
	}
	switch p := p.(type) {
	case *addrOf, *decay:
	case *varRef:
		// this, which is an object's address too: a base that is
		// the class's first member, where the class was not laid
		// out yet when the conversion was parsed (offsetPtr).
		if !isNonNull(p) {
			return nil, false
		}
	default:
		return nil, false
	}
	want := g.mirror(to.elem.unqual())
	var cur expr = &deref{node{from.elem, p.at()}, p}
	for steps := 0; ; steps++ {
		t := cur.ty()
		if steps > 0 && g.mirror(t.unqual()) == want {
			return &cast{node{to, p.at()}, &addrOf{node{ptrTo(t), p.at()}, cur}}, true
		}
		switch {
		case t.kind == kStruct && t.rec != nil && t.rec.complete && !t.rec.union && !t.rec.bytes && !t.rec.uptr && len(t.rec.fields) > 0:
			f := t.rec.fields[0]
			if f.off != 0 || f.bits >= 0 || f.t.sizeof() == 0 {
				return nil, false
			}
			cur = &member{node{f.t.qualified(t.q), p.at()}, cur, f}
		case t.kind == kArray && t.n > 0 && t.store == nil && !t.isVLA():
			ep := ptrTo(t.elem)
			cur = &deref{node{t.elem, p.at()}, &decay{node{ep, p.at()}, cur}}
		default:
			return nil, false
		}
	}
}

func (g *gen) tcast(e *cast) string {
	to, from := e.t, e.x.ty()
	if to.kind == kVoid {
		g.effect(e.x)
		return ""
	}
	if to.isPtr() {
		if c, ok := e.x.(*call); ok {
			if code, ok := g.tallocCall(c, to); ok {
				return code
			}
		}
		if code, ok := g.unionCast(e.x, to); ok {
			return code
		}
		if x, ok := g.firstMember(e.x, to); ok {
			return g.rv(x)
		}
		if code, ok := g.unionNumberCast(e.x, to); ok {
			return code
		}
		if softCast(e.x, to) {
			return fmt.Sprintf("c23.ConvSoft[%s](unsafe.Pointer(%s))", g.mirror(to.elem), g.rv(e.x))
		}
		if from.isPtr() && !from.isRef() && byteElem(to.elem) && !byteElem(from.elem) && from.elem.kind != kFunc {
			// A view as bytes of what may be a pointer to a type
			// that did not fit in what is left of its object, where
			// a byte may (c23.ByteView).
			return fmt.Sprintf("(*%s)(c23.ByteView(unsafe.Pointer(%s)))", g.mirror(to.elem), g.rv(e.x))
		}
		if isCxxFile(g.u.file) && from.isPtr() && constData(to) {
			switch same := g.gt(from) == g.gt(to); {
			case !same:
				// A view of the memory as constant data: read, and
				// never stored through.
				return fmt.Sprintf("c23.ConvLoad[%s](unsafe.Pointer(%s))", g.mirror(to.elem), g.rv(e.x))
			}
		} else if isCxxFile(g.u.file) && from.isPtr() && g.gt(from) == g.gt(to) && constData(from) && to.elem.q&qConst == 0 {
			// The const is taken off: what may be stored through
			// from here on is claimed.
			return fmt.Sprintf("c23.ConvHard[%s](unsafe.Pointer(%s))", g.mirror(to.elem), g.rv(e.x))
		}
	}
	x := g.rv(e.x)
	if s, ok := g.fenvOf(e); ok && !from.isPtr() && !to.isPtr() {
		return convertUnder(x, from, to, s)
	}
	return g.tconv(x, from, to)
}

// byteElem reports whether t, what a pointer points to, is a byte: a
// character type.
func byteElem(t *ctype) bool {
	return t.isInteger() && t.kind != kBool && t.isComplete() && t.sizeof() == 1
}

// constData reports whether t is a pointer to const data: integers,
// floats, and arrays and structs of them, which a pointer to const is
// only loaded through in C++. (Not bytes, which are a view of anything
// already, and not a class with a member that is mutable.) A cast to
// such a pointer claims nothing: Godot hashes a struct that holds a
// pointer to a function as its words, and that is no reason to take the
// pointer from the struct.
func constData(t *ctype) bool {
	if !t.isPtr() || t.isRef() {
		return false
	}
	e := t.elem
	if e.q&qConst == 0 || e.kind == kVoid || e.kind == kFunc || !e.isComplete() || e.sizeof() <= 1 || hasPointers(e) {
		return false
	}
	return !hasMutable(e)
}

func hasMutable(t *ctype) bool {
	for t.kind == kArray {
		t = t.elem
	}
	if t.kind != kStruct || t.rec == nil {
		return false
	}
	for _, f := range t.rec.fields {
		if f.mutable || hasMutable(f.t) {
			return true
		}
	}
	return false
}

// softCast reports whether the cast of x to the pointer type to is of
// what follows an object to another type: (U *)(t + n), where t points
// to a struct and U is another struct, with pointers. A program writes
// that for what it put after a header, and also where it put nothing
// (Godot's (Variant *)(message + 1), for a message with no arguments,
// which the next message follows): the conversion does not take the
// memory from what is there (c23.ConvSoft).
func softCast(x expr, to *ctype) bool {
	if target.ilp32() {
		return false
	}
	b, ok := x.(*binary)
	if !ok || b.op != "+" && b.op != "-" {
		return false
	}
	from := x.ty()
	if !from.isPtr() || from.isRef() || !to.isPtr() {
		return false
	}
	f, t := from.elem, to.elem
	if f.kind != kStruct || t.kind != kStruct || !f.rec.complete || !t.rec.complete || f.rec == t.rec {
		return false
	}
	if f.rec.union || t.rec.union || !hasPointers(t) {
		return false
	}
	return !isBaseOf(f, t) && !isBaseOf(t, f)
}

// tptrAdd is p, of C type pt, plus or minus i elements.
func (g *gen) tptrAdd(p string, pt *ctype, i expr, neg bool) string {
	var off string
	size := int64(1)
	if !pt.elem.isVLA() {
		size = g.elemSize(pt)
	}
	if pt.elem.isVLA() {
		sign := ""
		if neg {
			sign = "-"
		}
		off = fmt.Sprintf("%sint(%s)*int(%s)", sign, g.rv(i), g.vlaSize(pt.elem))
	} else if c, ok := i.(*intConst); ok {
		n := c.v * size
		if neg {
			n = -n
		}
		if n == 0 {
			return p
		}
		off = strconv.FormatInt(n, 10)
	} else {
		sign := ""
		if neg {
			sign = "-"
		}
		off = fmt.Sprintf("%sint(%s)", sign, g.rv(i))
		if size != 1 {
			off += fmt.Sprintf("*%d", size)
		}
	}
	gt := g.gt(pt)
	return g.retype(fmt.Sprintf("unsafe.Add(%s, %s)", g.unsafePtr(p, pt), off), "unsafe.Pointer", gt)
}

// tptrSub is p - q in elements, as the integer type t.
func (g *gen) tptrSub(p, q string, pt, t *ctype) string {
	return fmt.Sprintf("%s((int64(uintptr(%s)) - int64(uintptr(%s))) / %d)", goType(t), g.unsafePtr(p, pt), g.unsafePtr(q, pt), max(g.elemSize(pt), 1))
}

// tcompare compares the pointers of e.
func (g *gen) tcompare(e *binary) string {
	x, y := g.rvAddr(e.x), g.rvAddr(e.y)
	xt, yt := e.x.ty(), e.y.ty()
	if !xt.isPtr() && xt.kind != kNullptr {
		x, xt = g.tconv(x, xt, yt), yt // an integer: a null pointer constant
	}
	if !yt.isPtr() && yt.kind != kNullptr {
		y, yt = g.tconv(y, yt, xt), xt
	}
	if e.op == "==" || e.op == "!=" {
		if isNil(y) {
			return fmt.Sprintf("(%s %s nil)", x, e.op)
		}
		if isNil(x) {
			return fmt.Sprintf("(nil %s %s)", e.op, y)
		}
		if g.gt(xt) == g.gt(yt) {
			return fmt.Sprintf("(%s %s %s)", x, e.op, y)
		}
		return fmt.Sprintf("(%s %s %s)", g.unsafePtr(x, xt), e.op, g.unsafePtr(y, yt))
	}
	return fmt.Sprintf("(uintptr(%s) %s uintptr(%s))", g.unsafePtr(x, xt), e.op, g.unsafePtr(y, yt))
}

// Objects.

func (g *gen) tdeclareLocal(s *symbol) {
	if s.nrvo {
		g.names[s] = "(*sret)"
		return
	}
	g.localName(s)
	g.pending = append(g.pending, s) // declared where C declares it, or at the top (funcLit)
}

// localType is the Go type of the variable of the local s.
func (g *gen) localType(s *symbol) string {
	if s.t.isVLA() || overAligned(s) {
		return voidPtr // the pointer to its object
	}
	if align16(s) {
		return "*" + g.mirror(s.t)
	}
	return g.mirror(s.t)
}

// thoist declares the local s at the function's top.
func (g *gen) thoist(s *symbol) {
	n := g.localName(s)
	if align16(s) {
		fmt.Fprintf(&g.locals, "var %s__a c23.Slot16[%s]\n%s := %s__a.Ptr()\n_ = %s\n", n, g.mirror(s.t), n, n, n)
		return
	}
	fmt.Fprintf(&g.locals, "var %s %s\n_ = %s\n", n, g.localType(s), n)
}

// declareHere reports whether the local s, whose declaration is being
// generated, is declared here by Go too, and takes it off the list of
// those that are not yet.
func (g *gen) declareHere(s *symbol) bool {
	if !g.inPlace || g.fn == nil {
		return false
	}
	if n := len(g.frames); n > 0 && g.frames[n-1].kind == frSwitch {
		return false // a later case, which Go gives a scope of its own, may name it
	}
	if s.inExpr || !slices.Contains(g.declSyms, s) {
		// Not a declaration's, or one inside an expression (the length
		// of a variably modified type), which may be in a Go block of
		// its own.
		return false
	}
	for i, p := range g.pending {
		if p == s {
			g.pending = append(g.pending[:i:i], g.pending[i+1:]...)
			g.inBody[g.localName(s)] = true
			return true
		}
	}
	return false
}

// declare declares the local named n, of the Go type t, here: with the
// value v if that is not "". The blank use is taken out again if
// something reads the variable (usedLocals).
func (g *gen) declare(n, t, v string) {
	inner, conv := wholeConv(v, t)
	switch {
	case v == "" || conv && (inner == "0" || inner == "nil"):
		g.p("var %s %s", n, t) // Go's zero
	case conv && numLit.MatchString(inner):
		g.p("var %s %s = %s", n, t, inner)
	case conv:
		g.p("%s := %s", n, v)
	default:
		g.p("var %s %s = %s", n, t, v)
	}
	g.p("_ = %s", n)
}

var numLit = regexp.MustCompile(`^-?[0-9][0-9a-fA-FxX_.+eEpP-]*$`)

// wholeConv reports whether the Go expression v is a conversion to the
// type t, T(x) or (*T)(x), and gives its x.
func wholeConv(v, t string) (string, bool) {
	rest, ok := strings.CutPrefix(v, t+"(")
	if !ok {
		rest, ok = strings.CutPrefix(v, "("+t+")(")
	}
	if !ok || !strings.HasSuffix(rest, ")") {
		return "", false
	}
	rest = rest[:len(rest)-1]
	depth := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth < 0 {
				return "", false // the conversion's parenthesis closes before the end
			}
		case '"', '\'', '`':
			return "", false // not looked into
		}
	}
	return rest, depth == 0
}

// names reports whether the Go expression x names the variable n.
func names(x, n string) bool {
	for i := 0; ; {
		j := strings.Index(x[i:], n)
		if j < 0 {
			return false
		}
		i += j
		before := i == 0 || !identByte(x[i-1]) && x[i-1] != '.'
		after := i+len(n) == len(x) || !identByte(x[i+len(n)])
		if before && after {
			return true
		}
		i += len(n)
	}
}

func identByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func (g *gen) tlocalInit(s *symbol) {
	n := g.localName(s)
	if fs := g.flatSt; fs != nil && fs.in != 0 && !s.global {
		if fs.declared == nil {
			fs.declared = map[string]int{}
		}
		fs.declared[n] = fs.in
	}
	here := !s.global && !s.nrvo && g.declareHere(s)
	if s.t.isVLA() {
		alloc := fmt.Sprintf("c23.NewArrayT(%s, uintptr(%s))", g.typeDesc(g.mirror(baseElem(s.t))), g.vlaSize(s.t))
		if a := s.t.alignof(); a > 8 {
			alloc = fmt.Sprintf("c23.MallocAligned(%d, uintptr(%s))", a, g.vlaSize(s.t))
		}
		if here {
			g.declare(n, voidPtr, alloc)
		} else {
			g.p("%s = %s", n, alloc)
		}
		return
	}
	l := lval{x: n, t: s.t}
	m := g.mirror(s.t)
	if overAligned(s) {
		// A new one each time the declaration is reached.
		if here {
			g.declare(n, voidPtr, allocAligned(s))
		} else {
			g.p("%s = %s", n, allocAligned(s))
		}
		l.x = g.held(n, s.t)
		if s.init != nil {
			g.tinitObject(l.x, s.t, s.init)
		}
		if s.ctor != nil {
			g.effect(s.ctor)
		}
		return
	}
	if align16(s) {
		// As one that Go's declaration does not initialize.
		if here {
			g.p("var %s__a c23.Slot16[%s]", n, m)
			g.declare(n, g.localType(s), n+"__a.Ptr()")
		} else {
			g.p("*%s = %s{}", n, m)
		}
		if s.init != nil {
			g.tinitObject(g.object(s), s.t, s.init)
		}
		if s.ctor != nil {
			g.effect(s.ctor)
		}
		return
	}
	switch {
	case s.init != nil && s.init.scalar != nil:
		v := g.rv(s.init.scalar)
		if v0 := (&varRef{node{s.t, s.p}, s}); g.softPtr(v0) {
			v = g.soften(v0, v)
		}
		// Go's declaration is not in scope in its own value, as C's is
		// (void *p = &p).
		if here && !s.t.isAggregate() && !memValue(s.t) && !names(v, n) {
			if k, ok := s.init.scalar.(*intConst); ok && !s.t.isPtr() && s.t.kind != kNullptr {
				v = constLit(s.t, k.v)
			}
			g.declare(n, m, v)
			break
		}
		if here {
			g.declare(n, m, "")
		}
		g.tstore(l, v, s.init.scalar)
	case s.init != nil:
		// As one Go literal, if its values need no statements of their
		// own and do not name the object itself.
		var lit string
		ok := false
		if pre := g.capture(func() { lit, ok = g.initLit(s.t, s.init) }); pre != "" || names(lit, n) {
			ok = false
		}
		switch {
		case ok && here && lit == m+"{}":
			g.declare(n, m, "")
		case ok && here:
			g.p("%s := %s", n, lit)
			g.p("_ = %s", n)
		case ok:
			g.p("%s = %s", n, lit)
		case here:
			g.declare(n, m, "") // zero, each time it is reached
			g.tinitObject(n, s.t, s.init)
		default:
			g.p("%s = %s{}", n, m)
			g.tinitObject(n, s.t, s.init)
		}
	case here:
		// Without an initializer its value is indeterminate each time
		// the declaration is reached: Go's zero.
		g.declare(n, m, "")
	case !s.global && !s.t.isAggregate():
		// Declared at the function's top (a goto may pass this): set
		// here, so that the Go compiler does not keep its value from
		// one pass of a loop to the next (see localInit).
		g.p("%s = %s", n, g.zero(s.t))
	}
	if s.ctor != nil {
		g.effect(s.ctor)
	}
}

func (g *gen) tcompound(e *compoundLit) string {
	s := e.sym
	if s.global && g.refs != nil {
		g.refs[s] = true
	}
	if s.global {
		if s.tls {
			return fmt.Sprintf("(*c23.TLSGet[%s](%s))", g.mirror(s.t), g.globalName(s))
		}
		return g.tglobal(s)
	}
	n := g.localName(s)
	if overAligned(s) {
		g.p("%s = %s", n, allocAligned(s))
		n = g.held(n, s.t)
		if s.init != nil {
			g.tinitObject(n, s.t, s.init)
		}
		return n
	}
	n = g.object(s)
	if s.init != nil {
		if s.init.scalar != nil {
			g.tstore(lval{x: n, t: s.t}, g.rv(s.init.scalar), s.init.scalar)
		} else {
			g.p("%s = %s{}", n, g.mirror(s.t))
			g.tinitObject(n, s.t, s.init)
		}
	}
	return n
}

// unionHeld is the member of type t, which has a pointer, of the union
// u, whose pointers are in an object of the heap (types.go's unionPtr):
// the object that the union's pointer points to (internal/c23's
// UnionBox).
func (g *gen) unionHeld(u string, t *ctype) string {
	return fmt.Sprintf("(*c23.UnionBox[%s](&%s.p))", g.mirror(t), u)
}

// unionCast is the cast to the pointer type to of the address of the
// bytes of a union that has an interface value for its pointers, if e
// is one and to points to a type with pointers: C uses a union's bytes
// for a value that is none of its members (Godot's Variant keeps a
// String, an Array, a Callable in an array of bytes), and a pointer in
// those bytes would be one that nothing sees. The value is where a
// member with pointers is: in an object of its own, which the union's
// pointer points to.
func (g *gen) unionCast(e expr, to *ctype) (string, bool) {
	t := to.elem
	if t == nil || !to.isPtr() || !t.isComplete() || t.kind == kVoid || t.kind == kFunc || !hasPointers(t) {
		return "", false
	}
	// Through casts to other pointer types, to the address itself.
	for {
		c, ok := e.(*cast)
		if !ok || !c.t.isPtr() || !c.x.ty().isPtr() {
			break
		}
		e = c.x
	}
	// &a[0], the address of the first of the bytes: the array's.
	if a, ok := e.(*addrOf); ok {
		if d, ok := a.x.(*deref); ok {
			e = d.x
		}
	}
	if b, ok := e.(*binary); ok && b.op == "+" {
		if c, ok := b.y.(*intConst); ok && c.v == 0 {
			if _, ok := b.x.(*decay); ok {
				e = b.x
			}
		}
	}
	var of expr
	switch e := e.(type) {
	case *decay:
		of = e.x
	case *addrOf:
		of = e.x
	}
	var u string
	if pt := e.ty(); of == nil && pt.isPtr() && pt.elem != nil && pt.elem.kind == kStruct && pt.elem.rec.complete && pt.elem.rec.uptr {
		if t.kind == kStruct && t.rec == pt.elem.rec {
			return "", false // to the union's own type
		}
		// A pointer to the union, whatever it is the value of: C
		// lets it be converted to a pointer to a member.
		g.mirror(pt.elem)
		u = tderef(g.rv(e))
		return g.unionAs(u, t, to), true
	}
	if of == nil || !isLvalue(of) {
		return "", false
	}
	if m, ok := of.(*member); ok && m.f.bits < 0 && !hasPointers(m.t) {
		// A member with no pointer: the bytes.
		if xt := m.x.ty(); xt.kind != kStruct || !xt.rec.uptr || !isLvalue(m.x) {
			return "", false
		}
		g.mirror(m.x.ty())
		u = g.tlv(m.x, true).x
	} else if ot := of.ty(); ot.kind == kStruct && ot.rec.uptr {
		if t.kind == kStruct && t.rec == ot.rec {
			return "", false // to the union's own type
		}
		// The union itself.
		g.mirror(ot)
		u = g.tlv(of, true).x
	} else {
		return "", false
	}
	return g.unionAs(u, t, to), true
}

// unionAs is the pointer, of type to, to what the union u holds as a t,
// a type with pointers.
func (g *gen) unionAs(u string, t, to *ctype) string {
	return g.retype(fmt.Sprintf("c23.UnionBox[%s](&%s.p)", g.mirror(t), u), "*"+g.mirror(t), g.gt(to))
}

// unionClones gives the unions of x, an object of type t that was
// copied whole from another, boxes of their own for the members that
// are in one (internal/c23's UnionClone).
func (g *gen) unionClones(x string, t *ctype) {
	switch {
	case t.kind == kArray && t.n > 0 && !t.isVLA() && hasUnionPtr(t.elem):
		i := g.tmp("int")
		g.p("for %s = 0; %s < %d; %s++ {", i, i, t.n, i)
		g.unionClones(fmt.Sprintf("%s[%s]", x, i), t.elem)
		g.p("}")
	case t.kind == kStruct && t.rec.complete:
		g.mirror(t)
		if t.rec.uptr {
			g.p("c23.UnionClone(&%s.p)", x)
			return
		}
		if t.rec.bytes || t.rec.union {
			return
		}
		for i, f := range t.rec.fields {
			if f.bits < 0 && hasUnionPtr(f.t) && !zeroTail(t.rec, i) {
				g.unionClones(x+"."+g.fieldName(f, i), f.t)
			}
		}
	}
}

// hasUnionPtr reports whether a value of type t has in it, where Go
// has a field or an element for it, a union that has an interface value
// for its pointers.
func hasUnionPtr(t *ctype) bool {
	switch {
	case t.kind == kArray:
		return t.n > 0 && hasUnionPtr(t.elem)
	case t.kind == kStruct && t.rec.complete:
		if t.rec.uptr {
			return true
		}
		if t.rec.union {
			return false
		}
		for _, f := range t.rec.fields {
			if f.bits < 0 && hasUnionPtr(f.t) {
				return true
			}
		}
	}
	return false
}

// tat is the object of type ft at the offset off of x, an object of type
// t: a path of fields and elements where Go has one, so that nothing is
// unsafe.
func (g *gen) tat(x string, t *ctype, off int64, ft *ctype) string {
	want := g.mirror(ft)
	orig, origOff := x, off
	for {
		if off == 0 && g.mirror(t) == want {
			return x
		}
		switch {
		case t.kind == kArray && t.n > 0 && !t.isVLA() && t.elem.sizeof() > 0:
			i := off / t.elem.sizeof()
			if i >= t.n {
				break
			}
			x, off, t = fmt.Sprintf("%s[%d]", x, i), off-i*t.elem.sizeof(), t.elem
			continue
		case t.kind == kStruct && t.rec.complete:
			g.mirror(t)
			if t.rec.uptr {
				if off == 0 && hasPointers(ft) {
					return g.unionHeld(x, ft)
				}
			}
			if t.rec.bytes || t.rec.union {
				break
			}
			found := false
			for i, f := range t.rec.fields {
				if f.bits < 0 && off >= f.off && off < f.off+max(f.t.sizeof(), 1) && !zeroTail(t.rec, i) {
					x, off, t, found = x+"."+g.fieldName(f, i), off-f.off, f.t, true
					break
				}
			}
			if found {
				continue
			}
		}
		break
	}
	if origOff == 0 {
		return fmt.Sprintf("(*(*%s)(unsafe.Pointer(%s)))", want, taddr(orig))
	}
	return fmt.Sprintf("(*(*%s)(unsafe.Add(unsafe.Pointer(%s), %d)))", want, taddr(orig), origOff)
}

// tinitObject stores an initializer into the object x of type t, which
// is zero.
func (g *gen) tinitObject(x string, t *ctype, in *initializer) {
	if in.scalar != nil {
		g.tstore(lval{x: x, t: t}, g.rv(in.scalar), in.scalar)
		return
	}
	if g.fillFuncs(x, t, in) {
		return
	}
	for _, it := range in.items {
		x, t, base := g.initIn(x, t, it.in)
		off := it.off - base
		switch {
		case it.f != nil && it.f.bits >= 0:
			g.bitStore(addOff("(*c23.Void)(unsafe.Pointer("+taddr(x)+"))", off), it.f, g.rv(it.x), it.x)
		case it.zero:
			g.p("%s = %s{}", g.tat(x, t, off, it.t), g.mirror(it.t))
		default:
			dst := g.tat(x, t, off, it.t)
			if s, ok := it.x.(*strLit); ok && it.t.kind == kArray {
				n := min(it.t.sizeof(), s.t.sizeof())
				src := taddr(g.tlv(s, true).x)
				if q, ok := cString(s); ok {
					src = "c23.String(" + q + ")"
				}
				g.p("c23.Memcpy1((*c23.Void)(unsafe.Pointer(%s)), (*c23.Void)(unsafe.Pointer(%s)), %d)", taddr(dst), src, n)
				continue
			}
			g.tstore(lval{x: unionSet(dst), t: it.t}, g.rv(it.x), it.x)
		}
	}
}

// initIn is what an item of an initializer of x, a t, is in, if it is in
// the union in: the value of the union's member, its type, and where that
// begins, in the initializer's offsets.
func (g *gen) initIn(x string, t *ctype, in *initUnion) (string, *ctype, int64) {
	if in == nil {
		return x, t, 0
	}
	x, t, base := g.initIn(x, t, in.in)
	u := &ctype{kind: kStruct, rec: in.rec}
	return g.unionHeld(g.tat(x, t, in.off-base, u), in.f.t), in.f.t, in.off
}

var fdName = regexp.MustCompile(`^fd_[A-Za-z0-9_]+$`)

// fillFuncs initializes x, of type t, if it is an array of pointers to
// functions whose elements are all functions' addresses or null, as a
// table of virtual functions is: with one call, and a table of the
// descriptors' variables, where a statement for each element would be
// code. It reports whether it did.
func (g *gen) fillFuncs(x string, t *ctype, in *initializer) bool {
	if t.kind != kArray || t.elem.kind != kPtr || t.elem.elem.kind != kFunc || len(in.items) < 4 || int64(len(in.items)) != t.n {
		return false
	}
	w := t.elem.sizeof()
	var elems []string
	any := false
	for i, it := range in.items {
		if it.f != nil || it.zero || it.off != int64(i)*w {
			return false
		}
		v := "nil"
		if c, ok := it.x.(*intConst); !ok || c.v != 0 {
			v = g.rv(it.x)
			if !fdName.MatchString(v) {
				return false
			}
			v, any = "&"+v, true
		}
		elems = append(elems, v)
	}
	if !any {
		return false
	}
	g.fillN++
	tab := fmt.Sprintf("%sfill_%s%d", g.o.prefix, g.unitPre(), g.fillN)
	fmt.Fprintf(&g.vars, "var %s = [...]**c23.Void{%s}\n", tab, strings.Join(elems, ", "))
	g.p("c23.FillFuncs(unsafe.Pointer(%s), unsafe.Pointer(&%s), %d)", taddr(x), tab, len(elems))
	return true
}

func (g *gen) tglobalVar(s *symbol) {
	if s.vt != nil && ifaceTables() {
		g.vtableVar(s)
		return
	}
	name := g.names[s]
	if _, ok := libcVars[s.name]; ok && s.storage == sExtern && !s.defined {
		return // the library's object: found where it is used (tglobal)
	}
	if s.t.kind == kArray && s.t.n < 0 && s.storage == sExtern && !s.defined {
		if g.o.unit != "" && s.t.elem.isComplete() {
			if s.linkage == 'e' {
				g.info.sig(name, g.unitSig(s, s.t))
			}
			// Another unit's array, whose length this one does not
			// know: declared with one element, which the linker makes
			// the array that the other unit defines. (It is used
			// through its address only.)
			fmt.Fprintf(&g.vars, "var %s [1]%s\n", name, g.mirror(s.t.elem))
			if g.declared == nil {
				g.declared = map[*symbol]bool{}
			}
			g.declared[s] = true
		}
		return // declared, never defined: an error only if used
	}
	if s.t.kind == kArray && s.t.n < 0 {
		g.errorf(s.p, "array %q has no length", s.name)
	}
	if !s.t.isComplete() {
		if s.storage == sExtern && !s.defined {
			return
		}
		g.errorf(s.p, "storage size of %q isn't known", s.name)
	}
	shared := g.o.unit != "" && sharedVar(s)
	if g.o.unit != "" && s.linkage == 'e' {
		// What every unit that names the object must agree on: its
		// type, and how its Go variable holds it.
		how := ""
		switch {
		case s.tls:
			how = "thread_local "
		case overAligned(s):
			how = "aligned "
		case align16(s):
			how = "align16 "
		}
		if s.storage == sExtern && !s.defined {
			how = "extern " + how // (declared here: unitsAgree)
		}
		g.info.sig(name, how+g.unitSig(s, s.t))
	}
	if s.tls {
		// Each thread's, made when it first uses it.
		w := &g.vars
		if g.o.unit != "" {
			// (A unit's variables have no initializers that run: unitInits.)
			fmt.Fprintf(&g.vars, "var %s *c23.TLS\n", name)
			if !s.defined && s.storage == sExtern {
				return // another unit's, which says how it is made
			}
			w = &g.prelude
			fmt.Fprintf(w, "if %s == nil {\n%s = c23.NewTLS(func() *c23.Void {\n", name, name)
		} else {
			fmt.Fprintf(w, "var %s = c23.NewTLS(func() *c23.Void {\n", name)
		}
		fmt.Fprintf(w, "p := new(%s)\n", g.mirror(s.t))
		if s.init != nil || s.ctor != nil {
			// Its initializer runs for each thread, and names the
			// object being made.
			save, saveInd, saveSelf := g.out, g.ind, g.tlsSelf
			g.out, g.tlsSelf = w, s
			if s.init != nil {
				g.tinitObject("(*p)", s.t, s.init)
			}
			if s.ctor != nil {
				g.effect(s.ctor)
			}
			g.out, g.ind, g.tlsSelf = save, saveInd, saveSelf
		}
		w.WriteString("return (*c23.Void)(unsafe.Pointer(p))\n})\n")
		if g.o.unit != "" {
			w.WriteString("}\n" + initSplit)
		}
		return
	}
	if g.declared == nil {
		g.declared = map[*symbol]bool{}
	}
	x := name
	inDecl := false
	// Another's initializer may be in its declaration if it names this
	// one, whose value its own declaration gives: not if init does.
	defer func() { g.declared[s] = inDecl || s.init == nil && s.ctor == nil }()
	if s.allocSize > s.t.sizeof() {
		// With an initialized flexible array member: longer than its
		// type. The Go variable is the pointer to it.
		if g.o.unit != "" {
			fmt.Fprintf(&g.vars, "var %s *c23.Void\n", name)
			fmt.Fprintf(&g.prelude, "if %s == nil {\n%s = c23.AllocRaw(%d)\n}\n%s", name, name, s.allocSize, initSplit)
		} else {
			fmt.Fprintf(&g.vars, "var %s = c23.AllocRaw(%d)\n", name, s.allocSize)
		}
		x = g.tglobal(s)
	} else if overAligned(s) {
		if g.o.unit != "" {
			fmt.Fprintf(&g.vars, "var %s *c23.Void\n", name)
			fmt.Fprintf(&g.prelude, "if %s == nil {\n%s = %s\n}\n%s", name, name, allocAligned(s), initSplit)
		} else {
			fmt.Fprintf(&g.vars, "var %s = %s\n", name, allocAligned(s))
		}
		x = g.tglobal(s)
	} else if align16(s) {
		x = g.tglobal(s)
		if lit, ok := g.staticInitFor(s, shared); ok {
			if shared {
				g.vars.WriteString("//go:dupok\n")
			}
			fmt.Fprintf(&g.vars, "var %s = %s{V: %s}\n", name, "c23.A16["+g.mirror(s.t)+"]", lit)
			inDecl = true
		} else {
			fmt.Fprintf(&g.vars, "var %s c23.A16[%s]\n", name, g.mirror(s.t))
		}
	} else if lit, ok := g.staticInitFor(s, shared); ok {
		// Initialized where Go declares it.
		if shared {
			// By every unit that has the object, the same: the
			// linker keeps one.
			g.vars.WriteString("//go:dupok\n")
		}
		if s.t.isAggregate() {
			fmt.Fprintf(&g.vars, "var %s = %s\n", name, lit)
		} else {
			fmt.Fprintf(&g.vars, "var %s %s = %s\n", name, g.mirror(s.t), lit)
		}
		inDecl = true
	} else {
		fmt.Fprintf(&g.vars, "var %s %s\n", name, g.mirror(s.t))
	}
	if x == name && hasUnionPtr(s.t) {
		// The runtime knows where the unions of the heap are, from
		// its types and claims: of a variable's it is told.
		if g.o.unit != "" {
			fmt.Fprintf(&g.prelude, "\tc23.UnionGlobal(&%s)\n%s", name, initSplit)
		} else {
			fmt.Fprintf(&g.vars, "var _ = c23.UnionGlobal(&%s)\n", name)
		}
	}
	if g.o.unit != "" && !s.defined && s.storage == sExtern {
		return // another unit's: declared
	}
	save, saveInd := g.out, g.ind
	g.out, g.ind = &g.inits, 1
	if s.init != nil && !inDecl {
		if g.o.unit != "" && !constInit(s.init) {
			// A value that code computes (int n = f();): with the
			// initializers that run, in the order of the declarations,
			// when every unit's objects have their constants.
			g.out = &g.dynInits
		}
		g.tinitObject(x, s.t, s.init)
		g.out = &g.inits
	}
	if s.ctor != nil {
		if g.o.unit != "" {
			// What runs code is run when every unit's objects are
			// made and have their constants (unitInits); and once, if
			// other units have the object too.
			g.out = &g.dynInits
			if shared {
				fmt.Fprintf(&g.vars, "var %s__once bool\n", name)
				g.p("if !%s__once {", name)
				g.p("%s__once = true", name)
			}
			g.effect(s.ctor)
			if shared {
				g.p("}")
			}
		} else {
			g.effect(s.ctor)
		}
	}
	g.out, g.ind = save, saveInd
	for _, b := range []*strings.Builder{&g.inits, &g.dynInits} {
		if n := b.Len(); n > 0 && !strings.HasSuffix(b.String()[max(n-len(initSplit), 0):], initSplit) {
			b.WriteString(initSplit) // the next object's is on its own
		}
	}
}

// constInit reports whether the initializer is of constants and
// addresses: what C++ initializes an object with before any code runs.
func constInit(in *initializer) bool {
	if in.scalar != nil {
		return staticInit(in.scalar)
	}
	for _, it := range in.items {
		if it.x != nil && !staticInit(it.x) {
			return false
		}
	}
	return true
}

// staticInitFor is staticInit. An object that several units define
// (shared) is declared with its value by each, //go:dupok.
func (g *gen) staticInitFor(s *symbol, shared bool) (string, bool) {
	lit, ok := g.staticInit(s)
	if ok && g.o.unit != "" {
		// What Go would compute as the package starts (a call, an
		// address that is not an element's or a field's): a unit's
		// variables are given such values by its own function.
		for _, call := range []string{"unsafe.Add(", "c23.String(", "c23.LabelAddr(", "c23.Addr(", "c23.Conv", "c23.ByteView(", "math.", "c23_simd."} {
			if strings.Contains(lit, call) {
				return "", false
			}
		}
	}
	return lit, ok
}

// cString is the string literal s as a Go string constant, if its
// characters are bytes: the compiler puts the 0 byte after it.
func cString(s *strLit) (string, bool) {
	if s.t.elem.sizeof() != 1 {
		return "", false
	}
	return strconv.Quote(s.data), true
}

// staticInit is the initializer of the object s as a Go expression for
// its declaration, if it can be one: a constant, or a composite literal
// of them and of addresses. It cannot where Go would see a cycle that C
// does not (an object whose initializer has its own address, or that of
// an object declared after it, which may have this one's): the
// expression may only name objects declared before, which makes the
// references of declarations go one way. A function's address is left
// to func init too: its descriptor is made there, and a function may
// use the object. So are a union's members, and what Go sees as bytes.
func (g *gen) staticInit(s *symbol) (string, bool) {
	if s.init == nil || s.tls {
		return "", false
	}
	g.refs, g.refFunc, g.refLoad = map[*symbol]bool{}, false, false
	var lit string
	ok := false
	pre := g.capture(func() { lit, ok = g.initLit(s.t, s.init) })
	refs, refFunc := g.refs, g.refFunc
	g.refs, g.refFunc = nil, false
	if !ok || pre != "" || refFunc || g.refLoad && g.o.unit != "" {
		// (What is loaded is what Go would load as the package starts.)
		return "", false
	}
	for r := range refs {
		if r == s || !g.declared[r] {
			return "", false
		}
	}
	return lit, true
}

// An initNode is an object's initializer as a tree: a value, or the
// members and elements that have one.
type initNode struct {
	t    *ctype
	leaf string
	kids map[int64]*initNode // by field index, or by element
}

// initLit is the initializer in of an object of type t as a Go
// expression.
func (g *gen) initLit(t *ctype, in *initializer) (string, bool) {
	if in.scalar != nil {
		if t.isAggregate() {
			return "", false
		}
		return g.initLeaf(t, in.scalar)
	}
	root := &initNode{t: t}
	for _, it := range in.items {
		switch {
		case it.zero:
			continue
		case it.f != nil && it.f.bits >= 0 || it.in != nil:
			return "", false
		}
		leaf, ok := g.initLeaf(it.t, it.x)
		if !ok {
			return "", false
		}
		// Down to the member or element at the item's offset.
		n, off := root, it.off
		for !(off == 0 && g.mirror(n.t) == g.mirror(it.t)) {
			if n.t.store != nil {
				return "", false
			}
			var i int64
			var kt *ctype
			switch {
			case n.t.kind == kArray && n.t.n > 0 && !n.t.isVLA() && n.t.elem.sizeof() > 0:
				i = off / n.t.elem.sizeof()
				if i >= n.t.n {
					return "", false
				}
				kt, off = n.t.elem, off-i*n.t.elem.sizeof()
			case n.t.kind == kStruct && n.t.rec.complete:
				g.mirror(n.t)
				if n.t.rec.bytes || n.t.rec.union {
					return "", false
				}
				i = -1
				for k, f := range n.t.rec.fields {
					if f.bits < 0 && off >= f.off && off < f.off+max(f.t.sizeof(), 1) && !zeroTail(n.t.rec, k) {
						i, kt, off = int64(k), f.t, off-f.off
						break
					}
				}
				if i < 0 {
					return "", false
				}
			default:
				return "", false
			}
			if n.kids == nil {
				n.kids = map[int64]*initNode{}
			}
			if n.kids[i] == nil {
				n.kids[i] = &initNode{t: kt}
			}
			n = n.kids[i]
		}
		n.leaf, n.kids = leaf, nil // a later initializer of the same object wins
	}
	return g.initNodeLit(root), true
}

// initLeaf is the value x that initializes an object of type t, as a Go
// expression of the object's type in memory.
func (g *gen) initLeaf(t *ctype, x expr) (string, bool) {
	if s, ok := x.(*strLit); ok && t.kind == kArray {
		if _, ok := cString(s); ok && t.n > 0 {
			return g.mirror(t) + "{" + arrayElems(s.data, 1, t.elem.isUnsigned()) + "}", true
		}
		return "", false
	}
	if t.isAggregate() || memValue(t) || t.q&qAtomic != 0 {
		return "", false
	}
	v := g.rv(x)
	// A constant has the type of what it initializes: 1, not int32(1).
	if m := constConv.FindStringSubmatch(v); m != nil && m[1] == goType(t) {
		v = m[2]
	} else if m := floatConv.FindStringSubmatch(v); m != nil && m[1] == goType(t) {
		v = m[2]
	}
	return v, true
}

var floatConv = regexp.MustCompile(`^(c23\.(?:Float|Double)|float(?:32|64))\(([-+0-9.e]+)\)$`)

func (g *gen) initNodeLit(n *initNode) string {
	if n.kids == nil {
		if n.leaf == "" {
			return g.mirror(n.t) + "{}"
		}
		return n.leaf
	}
	var keys []int64
	for k := range n.kids {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	var parts []string
	inOrder := true // elements 0, 1, 2...: no keys
	for i, k := range keys {
		inOrder = inOrder && k == int64(i)
	}
	for _, k := range keys {
		v := g.initNodeLit(n.kids[k])
		switch {
		case n.t.kind == kStruct:
			parts = append(parts, g.fieldName(n.t.rec.fields[k], int(k))+": "+v)
		case inOrder:
			parts = append(parts, v)
		default:
			parts = append(parts, fmt.Sprintf("%d: %s", k, v))
		}
	}
	return g.mirror(n.t) + "{" + strings.Join(parts, ", ") + "}"
}

// tstr is the Go variable of the string literal s, whose characters are
// wider than a byte: an array.
func (g *gen) tstr(s *strLit) string {
	key := s.t.elem.String() + "|" + s.data
	if n, ok := g.strs[key]; ok {
		return n
	}
	n := fmt.Sprintf("%ss_%s%d", g.o.prefix, g.unitPre(), len(g.strs))
	g.strs[key] = n
	esz := s.t.elem.sizeof()
	data := s.data + strings.Repeat("\x00", int(esz))
	fmt.Fprintf(&g.vars, "var %s = [%d]%s{%s}\n", n, int64(len(data))/esz, g.mirror(s.t.elem), arrayElems(data, esz, s.t.elem.isUnsigned()))
	return n
}

// cstrVar is the Go variable of the string literal s of bytes, for the
// declarations that have its address.
func (g *gen) cstrVar(s *strLit) string {
	key := "decl|" + s.data
	if n, ok := g.strs[key]; ok {
		return n
	}
	n := fmt.Sprintf("%ss_%s%d", g.o.prefix, g.unitPre(), len(g.strs))
	g.strs[key] = n
	fmt.Fprintf(&g.vars, "var %s = [%d]c23.Char{%s}\n", n, len(s.data)+1, arrayElems(s.data+"\x00", 1, false))
	return n
}

// arrayElems is the elements of a Go array literal whose elements, of
// size bytes each, are the characters of data: a letter where one is
// meant, and nothing for the zeros it ends with, which Go's array has.
// The array is data of the program then, as C's is. (A call that made
// it of a Go string, c23.Lit, was a statement of the package's
// initialization for each literal: ten thousand of them in Godot's
// core, in one function that took the compiler a minute and a half.)
func arrayElems(data string, size int64, unsigned bool) string {
	n := int64(len(data)) / size
	val := func(i int64) uint64 {
		var v uint64
		for k := int64(0); k < size; k++ {
			v |= uint64(data[i*size+k]) << (8 * k)
		}
		return v
	}
	for n > 0 && val(n-1) == 0 {
		n--
	}
	var b strings.Builder
	for i := int64(0); i < n; i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		switch v := val(i); {
		case v >= ' ' && v < 0x7f && v != '\'' && v != '\\':
			fmt.Fprintf(&b, "'%c'", rune(v))
		case !unsigned && size < 8 && v>>(8*size-1) != 0:
			fmt.Fprintf(&b, "%d", int64(v)-1<<(8*size))
		default:
			fmt.Fprintf(&b, "%d", v)
		}
	}
	return b.String()
}

// Functions.

func (g *gen) tfuncSig(ft *funcType, names []string) string {
	var ps []string
	if ft.ret.kind == kStruct && names != nil {
		ps = append(ps, "sret "+g.gt(ft.ret))
	} else if ft.ret.kind == kStruct {
		ps = append(ps, g.gt(ft.ret))
	}
	for i, pt := range ft.params {
		if names != nil {
			ps = append(ps, names[i]+" "+g.gt(pt))
		} else {
			ps = append(ps, g.gt(pt))
		}
	}
	if ft.variadic || !ft.proto && len(ft.params) == 0 {
		if names != nil {
			ps = append(ps, "va ...any")
		} else {
			ps = append(ps, "...any")
		}
	}
	res := ""
	if ft.ret.kind != kVoid && ft.ret.kind != kStruct {
		res = " " + g.gt(ft.ret)
	}
	return fmt.Sprintf("func(%s)%s", strings.Join(ps, ", "), res)
}

// tfuncPtr is the pointer to the function s: to its descriptor, a
// c23.Func.
func (g *gen) tfuncPtr(s *symbol) string {
	g.refFunc = true
	name := g.funcName(s, s.p)
	if name == "" {
		return "(*c23.Void)(nil)" // weak, and not defined
	}
	f := name
	if isLibcGo(name) {
		// The library's: its pointers are unsafe.Pointer already.
		f = g.libcAdapter(name, s)
	} else {
		ft := s.t.fn
		if t := g.calleeType(s); t != nil {
			ft = t.fn
		}
		f = g.erased(name, ft)
	}
	if s.nested {
		return fmt.Sprintf("c23.NewFunc(%s)", f)
	}
	d := "fd_" + strings.ReplaceAll(name, ".", "_")
	// The function itself is what its descriptor holds, as a function
	// of the type that calls through pointers have, if the two types
	// differ only in what their pointers point to: no function is made
	// to stand between.
	direct := ""
	if !isLibcGo(name) {
		ft := s.t.fn
		if t := g.calleeType(s); t != nil {
			ft = t.fn
		}
		if sameCall(ft) && !g.convertsParams(ft) {
			direct = name
		}
	}
	if !g.descs[d] {
		g.descs[d] = true
		fmt.Fprintf(&g.vars, "var %s *c23.Void\n", d)
		ft := s.t.fn
		if t := g.calleeType(s); t != nil {
			ft = t.fn
		}
		switch {
		case direct != "":
			// In the table of the functions of its Go type.
			g.fdEntry(g.funcSig(ft, nil), g.erasedSig(ft), name, d)
		case !isLibcGo(name) && g.typedCall(ft) && g.o.unit != "":
			// The function itself, of its own type: what converts
			// the pointers for a call of another type is made of
			// it when there is one, by its type.
			g.fdEntryTyped(g.funcSig(ft, nil), g.erasedSig(ft), name, d, g.erasedMaker(ft))
		case !isLibcGo(name) && g.typedCall(ft):
			fmt.Fprintf(&g.descInit, "%s = c23.NewFuncTyped(%s, %s)\n%s", d, name, g.erasedMaker(ft), initSplit)
		case strings.HasPrefix(f, "func(") && g.o.unit != "":
			// The function that the descriptor calls it through is
			// one function, which every unit that makes the
			// descriptor defines: a function literal would be one
			// more function for each unit.
			fa := "fa_" + strings.TrimPrefix(d, "fd_")
			fmt.Fprintf(&g.funcs, "//go:dupok\nfunc %s%s\n\n", fa, strings.TrimPrefix(f, "func"))
			g.fdEntry(g.erasedSig(ft), g.erasedSig(ft), fa, d)
		case g.o.unit != "":
			fmt.Fprintf(&g.descInit, "if %s == nil {\n%s = c23.NewFunc(%s)\n}\n%s", d, d, f, initSplit)
		default:
			fmt.Fprintf(&g.descInit, "%s = c23.NewFunc(%s)\n%s", d, f, initSplit)
		}
	}
	return d
}

// tbuiltin is the builtin e, if the 1:1 translation has its own.
func (g *gen) tbuiltin(e *builtinCall) (string, bool) {
	// whole reports whether p, an argument, points to an object of n
	// bytes whose Go type is its pointer's: one Go's assignment copies.
	whole := func(p expr, n int64) (string, bool) {
		t := p.ty()
		if !t.isPtr() || !t.elem.isComplete() || t.elem.sizeof() != n || n == 0 || g.gt(t) != "*"+g.mirror(t.elem) {
			return "", false
		}
		return g.mirror(t.elem), true
	}
	switch e.name {
	case "cxx_adjust":
		// this for a call through a pointer to a member function.
		t := e.args[0].ty()
		p, n := g.rv(e.args[0]), g.rv(e.args[1])
		if t.elem.kind == kStruct && t.elem.rec.complete && !isGoType(t.elem) {
			return fmt.Sprintf("c23.Adjust(%s, int(%s))", p, n), true
		}
		// (A class that is declared only is no type for a generic
		// function: each unit's is its own.)
		return g.retype(fmt.Sprintf("c23.AdjustVoid(%s, int(%s))", g.vptr(p, t), n), voidPtr, g.gt(t)), true
	case "cxx_zero":
		n := e.args[1].(*intConst).v
		if a, ok := e.args[0].(*addrOf); ok {
			if m, ok := a.x.(*member); ok && m.f.off == 0 && m.f.bits < 0 {
				if u := m.x.ty(); u.kind == kStruct && u.rec.union && u.rec.uptr && n == u.rec.ubytes && !hasPointers(m.f.t) && isLvalue(m.x) {
					// All the bytes of a union that keeps its pointers
					// apart: they hold none.
					g.p("%s.b = [%d]byte{}", g.tlv(m.x, false).x, n)
					return "", true
				}
			}
		}
		p := g.rv(e.args[0])
		if m, ok := whole(e.args[0], n); ok {
			g.p("%s = %s{}", tderef(p), m)
		} else if n > 0 {
			g.p("c23.Memset1(%s, 0, %d)", g.vptr(p, e.args[0].ty()), n)
		}
		return "", true
	case "cxx_copy":
		n := e.args[2].(*intConst).v
		// Arrays, whole: by Go's assignment.
		array := func(x expr) (expr, string) {
			if d, ok := x.(*decay); ok && d.x.ty().kind == kArray && d.x.ty().store == nil && !d.x.ty().isVLA() && d.x.ty().sizeof() == n && isLvalue(d.x) {
				if m, ok := d.x.(*member); ok && shortStruct(m.x.ty()) {
					return nil, ""
				}
				return d.x, g.mirror(d.x.ty())
			}
			return nil, ""
		}
		if a, m := array(e.args[0]); a != nil {
			if b, m2 := array(e.args[1]); b != nil && m == m2 && !hasUnionPtr(a.ty()) {
				src := g.tlv(b, false).x
				g.p("%s = %s", g.tlv(a, false).x, src)
				return "", true
			}
		}
		dst, src := g.rv(e.args[0]), g.rv(e.args[1])
		m, ok := whole(e.args[0], n)
		if m2, ok2 := whole(e.args[1], n); ok && ok2 && m == m2 {
			g.p("%s = %s", tderef(dst), tderef(src))
		} else if n > 0 {
			g.p("c23.Memcpy1(%s, %s, %d)", g.vptr(dst, e.args[0].ty()), g.vptr(src, e.args[1].ty()), n)
		}
		return "", true
	case "alloca":
		return fmt.Sprintf("c23.AllocRaw(uint64(%s))", g.rv(e.args[0])), true
	}
	return "", false
}

// constFunc is the function that x, a pointer to one, is: the value of a
// constant that is initialized with it (constexpr auto f = C::g;).
func constFunc(x expr) *varRef {
	v, ok := x.(*varRef)
	if !ok || v.sym.kind != symVar || v.sym.t.q&qConst == 0 || v.sym.t.q&qVolatile != 0 || v.sym.t.isRef() || v.sym.init == nil || v.sym.init.scalar == nil {
		return nil
	}
	x = v.sym.init.scalar
	for {
		switch e := x.(type) {
		case *cast:
			if !sameType(e.t.unqual(), e.x.ty().unqual()) {
				return nil
			}
			x = e.x
			continue
		case *decay:
			x = e.x
			continue
		case *addrOf:
			x = e.x
			continue
		case *varRef:
			if e.sym.kind == symFunc {
				return e
			}
		}
		return nil
	}
}

// et is the Go type of a C value of type t in a call through a pointer
// to a function: every pointer a *c23.Void, so that functions
// whose types differ only in what their pointers point to, which C and
// C++ let a pointer call, have one Go type.
func (g *gen) et(t *ctype) string {
	switch t.kind {
	case kPtr, kNullptr, kStruct, kArray:
		return voidPtr
	}
	return goType(t)
}

// retWords is the Go type of the result of a call through a pointer to a
// function that returns t, if t is a small struct without pointers and
// not one of C++'s that is made where it is returned to: its words. The
// result is then no variable that the function called has the address
// of, and so is not moved to the heap, as one of a call that Go does not
// know the function of is. It is "" if t is returned through its address,
// or is no struct.
func retWords(t *ctype) string {
	const most = 8 // what Go returns in registers
	if t.kind != kStruct || !t.rec.complete || target.ptrSize != 8 || t.q&(qAtomic|qVolatile) != 0 {
		return ""
	}
	n := (t.sizeof() + 7) / 8
	if n == 0 || n > most || t.rec.align > 16 || hasPointers(t) || hasGoType(t) || nontrivialABI(t) {
		return ""
	}
	return fmt.Sprintf("c23.R%d", n)
}

// hasGoType reports whether t is, or has in it, a class that is one of
// Go's types (goTypes).
func hasGoType(t *ctype) bool {
	switch t.kind {
	case kArray:
		return hasGoType(t.elem)
	case kStruct:
		if isGoType(t) {
			return true
		}
		for _, f := range t.rec.fields {
			if hasGoType(f.t) {
				return true
			}
		}
	}
	return false
}

// erasedSig is the Go type of a function of type ft as a pointer to a
// function calls it.
func (g *gen) erasedSig(ft *funcType) string {
	var ps []string
	if r := retWords(ft.ret); r != "" && !ft.variadic && (ft.proto || len(ft.params) > 0) {
		for _, pt := range ft.params {
			ps = append(ps, g.et(pt))
		}
		return fmt.Sprintf("func(%s) %s", strings.Join(ps, ", "), r)
	}
	if ft.ret.kind == kStruct {
		ps = append(ps, voidPtr)
	}
	for _, pt := range ft.params {
		ps = append(ps, g.et(pt))
	}
	if ft.variadic || !ft.proto && len(ft.params) == 0 {
		ps = append(ps, "...any")
	}
	res := ""
	if ft.ret.kind != kVoid && ft.ret.kind != kStruct {
		res = " " + g.et(ft.ret)
	}
	return fmt.Sprintf("func(%s)%s", strings.Join(ps, ", "), res)
}

// sameCall reports whether a function of type ft is called as one of
// erasedSig's type is: its Go type has pointers where that has
// pointers, and nothing else of them differs. Not so if it takes a
// struct, which a call through a pointer passes the address of, or has
// no prototype.
func sameCall(ft *funcType) bool {
	if !ft.proto && len(ft.params) == 0 || retWords(ft.ret) != "" {
		return false
	}
	for _, pt := range ft.params {
		if pt.kind == kStruct || pt.kind == kArray {
			return false
		}
	}
	return true
}

// convertsParams reports whether a call through a pointer to a function
// of type ft converts a pointer that it is given to a pointer of a type:
// a parameter that points to something other than bytes, or to nothing
// that is said. Such a function is not its descriptor's own
// (tfuncPtr's direct): what the call passes is whatever the program had
// a pointer to, of the type that the pointer to the function was cast
// to, or that the table of virtual functions it was found in is of, and
// the function loads and stores through its parameter with no check. So
// the conversion is made, and checked, by the function that stands
// between (erased).
//
// A virtual function is no exception: the call's own types are the
// function's only if the table is the class's, and it is not if the
// program stored another class's table in the object or copied an
// object of another class over it. The conversions cost a virtual call
// about 45 cycles for each pointer (this is one).
func (g *gen) convertsParams(ft *funcType) bool {
	for _, pt := range ft.params {
		if g.et(pt) != voidPtr {
			continue
		}
		switch g.gt(pt) {
		case voidPtr, "*c23.Char", "*c23.UChar", "*c23.SChar", "*uint8", "*int8", "*byte":
			continue
		}
		return true
	}
	return false
}

// typedCall reports whether a call through a pointer to a function of
// type ft calls the function it finds with the pointers that it has,
// of the types that they have, when the function is of that very type
// (c23.Typed): what a call of the function by its name does. The
// function that converts each pointer, checked (erased), is then for
// the calls through pointers of other types only.
func (g *gen) typedCall(ft *funcType) bool {
	return sameCall(ft) && !ft.variadic && ft.ret.kind != kStruct && g.convertsParams(ft)
}

// erasedMaker is the name of the function that makes, of a function
// whose pointers are to types (typedCall) and that is called as
// erasedSig(ft) has it, the function of that type that calls through
// pointers of other types call: it converts each pointer that it is
// given to the type of the function's parameter, checked
// (c23.ConvArg), and calls the function with them. One for all the
// functions that are called alike, where there was one for each
// function.
func (g *gen) erasedMaker(ft *funcType) string {
	es := g.erasedSig(ft)
	h := sha256.Sum256([]byte(es))
	name := fmt.Sprintf("%sfe_%x", g.o.prefix, h[:8])
	if g.descs[name] {
		return name
	}
	g.descs[name] = true
	var ps, args []string
	for i, pt := range ft.params {
		a := fmt.Sprintf("a%d", i)
		ps = append(ps, a+" "+g.et(pt))
		if g.et(pt) == voidPtr {
			a = fmt.Sprintf("c23.ConvArg(unsafe.Pointer(%s), typ, %d)", a, i)
		}
		args = append(args, a)
	}
	res, call := "", fmt.Sprintf("g(%s)", strings.Join(args, ", "))
	if ft.ret.kind != kVoid {
		res, call = " "+g.et(ft.ret), "return "+call
	}
	dup := ""
	if g.o.unit != "" {
		dup = "//go:dupok\n"
	}
	fmt.Fprintf(&g.funcs, "%sfunc %s(f, typ unsafe.Pointer) any {\n\tg := c23.AsFunc[%s](f)\n\treturn func(%s)%s { %s }\n}\n\n", dup, name, es, strings.Join(ps, ", "), res, call)
	g.uses["c23"] = true
	return name
}

// typedSlow is the name of the function that makes, of a pointer to a
// function that is not of the Go type typed (of C's ft), a function of
// that type: one that calls it as calls through pointers do, with every
// pointer an unsafe.Pointer.
func (g *gen) typedSlow(ft *funcType, typed string) string {
	h := sha256.Sum256([]byte(typed))
	name := fmt.Sprintf("%sfb_%x", g.o.prefix, h[:8])
	if g.descs[name] {
		return name
	}
	g.descs[name] = true
	var ps, args []string
	for i, pt := range ft.params {
		a := fmt.Sprintf("a%d", i)
		ps = append(ps, a+" "+g.gt(pt))
		if g.et(pt) == voidPtr {
			a = g.retype(a, g.gt(pt), voidPtr)
		}
		args = append(args, a)
	}
	res, call := "", fmt.Sprintf("e(%s)", strings.Join(args, ", "))
	switch rt := ft.ret; {
	case rt.kind == kVoid:
	case g.et(rt) == voidPtr:
		res, call = " "+g.gt(rt), "return "+g.retype(call, voidPtr, g.gt(rt))
	default:
		res, call = " "+g.gt(rt), "return "+call
	}
	dup := ""
	if g.o.unit != "" {
		dup = "//go:dupok\n"
	}
	fmt.Fprintf(&g.funcs, "%sfunc %s(p *c23.Void) unsafe.Pointer {\n\te := c23.FuncOf[%s](p)\n\treturn c23.FuncPtr(func(%s)%s { %s })\n}\n\n", dup, name, g.erasedSig(ft), strings.Join(ps, ", "), res, call)
	return name
}

// erased is the Go function literal that calls the function name, of
// type ft, with erasedSig's type.
func (g *gen) erased(name string, ft *funcType) string {
	var ps, args []string
	words := retWords(ft.ret)
	if ft.variadic || !ft.proto && len(ft.params) == 0 {
		words = ""
	}
	if words != "" {
		args = append(args, fmt.Sprintf("c23.RPtr[%s](&r)", g.mirror(ft.ret)))
	} else if ft.ret.kind == kStruct {
		ps = append(ps, "sret "+voidPtr)
		args = append(args, g.retype("sret", voidPtr, g.gt(ft.ret)))
	}
	for i, pt := range ft.params {
		a := fmt.Sprintf("a%d", i)
		ps = append(ps, a+" "+g.et(pt))
		if g.et(pt) == voidPtr {
			a = g.retype(a, voidPtr, g.gt(pt))
		}
		args = append(args, a)
	}
	if ft.variadic || !ft.proto && len(ft.params) == 0 {
		ps = append(ps, "va ...any")
		args = append(args, "va...")
	}
	call := fmt.Sprintf("%s(%s)", name, strings.Join(args, ", "))
	switch {
	case words != "":
		return fmt.Sprintf("func(%s) (r %s) { %s; return }", strings.Join(ps, ", "), words, call)
	case ft.ret.kind == kVoid || ft.ret.kind == kStruct:
		return fmt.Sprintf("func(%s) { %s }", strings.Join(ps, ", "), call)
	case g.et(ft.ret) == voidPtr:
		return fmt.Sprintf("func(%s) %s { return %s }", strings.Join(ps, ", "), voidPtr, g.retype(call, g.gt(ft.ret), voidPtr))
	}
	return fmt.Sprintf("func(%s) %s { return %s }", strings.Join(ps, ", "), g.et(ft.ret), call)
}

// thinLibc are the library's functions that 1:1 code calls on Go's
// pointers, without a *c23.Void made of each.
var thinLibc = map[string]string{
	"strlen": "c23.Strlen1", "strcmp": "c23.Strcmp1", "memcpy": "c23.Memcpy1", "memmove": "c23.Memcpy1",
	"memset": "c23.Memset1", "free": "c23.Free1", "malloc": "c23.AllocRaw", "realloc": "c23.ReallocRaw",
}

// libcCallee reports whether the call c is to a function of the
// library, by its name: the name.
func (g *gen) libcCallee(c *call) (string, bool) {
	d, ok := c.fn.(*decay)
	if !ok {
		return "", false
	}
	v, ok := d.x.(*varRef)
	if !ok || v.sym.kind != symFunc || v.sym.defined || g.ext[v.sym.name] != nil && g.ext[v.sym.name].defined {
		return "", false
	}
	if _, ok := libc[v.sym.name]; !ok {
		return "", false
	}
	return v.sym.name, true
}

// smallCopy writes the call c, whose value is not used, if it is memcpy
// of all of a variable that is an integer, a float or a vector, from or
// to anywhere, as the load or the store that it is (which is how C that
// is careful loads and stores integers at any address):
//
//	memcpy(&v, p, sizeof v);
func (g *gen) smallCopy(c *call) bool {
	lib, ok := g.libcCallee(c)
	if !ok || lib != "memcpy" && lib != "memmove" || len(c.args) != 3 {
		return false
	}
	n, ok := c.args[2].(*intConst)
	if !ok {
		return false
	}
	strip := func(x expr) expr {
		for {
			k, ok := x.(*cast)
			if !ok || !k.x.ty().isPtr() || k.x.ty().isRef() || k.x.ty().elem.kind == kFunc {
				return x
			}
			x = k.x
		}
	}
	variable := func(x expr) *varRef {
		a, ok := strip(x).(*addrOf)
		if !ok {
			return nil
		}
		v, ok := a.x.(*varRef)
		if !ok || v.sym.kind != symVar {
			return nil
		}
		if t := v.sym.t; !directScalar(t) || t.q&qVolatile != 0 || t.kind == kBool || t.sizeof() != n.v || t.isBitInt() {
			return nil
		}
		return v
	}
	// Not what is known to have pointers where the integer is; nor a
	// store of as much as a pointer to what may.
	plain := func(x expr, store bool) bool {
		t := strip(x).ty()
		if !t.isPtr() || !t.elem.isComplete() && t.elem.kind != kVoid || hasPointers(t.elem) {
			return false
		}
		return !store || n.v < target.ptrSize || t.elem.kind != kVoid && t.elem.sizeof() > 1
	}
	var to, from expr
	if v := variable(c.args[0]); v != nil && plain(c.args[1], false) {
		t := v.sym.t.unqual()
		to, from = v, &deref{node{t, c.p}, &cast{node{ptrTo(t), c.p}, strip(c.args[1])}}
	} else if v := variable(c.args[1]); v != nil && plain(c.args[0], true) {
		t := v.sym.t.unqual()
		to, from = &deref{node{t, c.p}, &cast{node{ptrTo(t), c.p}, strip(c.args[0])}}, v
	} else {
		return false
	}
	g.assign(&assign{node{to.ty().unqual(), c.p}, "=", to, from, to.ty().unqual()}, false)
	return true
}

// unionMove is the call c of __cc_union_move(&a, &b, sizeof a), a and b
// unions of one type that keeps its pointers apart, in place: a is
// assigned b, whose value is then a's (c23.UnionMoveRef), and not copied
// for it: a runtime call, only if there is one.
func (g *gen) unionMove(c *call) (string, bool) {
	if len(c.args) != 3 {
		return "", false
	}
	union := func(e expr) (expr, bool) {
		for {
			ce, ok := e.(*cast)
			if !ok {
				break
			}
			e = ce.x
		}
		a, ok := e.(*addrOf)
		if !ok || !isLvalue(a.x) {
			return nil, false
		}
		t := a.x.ty()
		return a.x, t.kind == kStruct && t.rec != nil && t.rec.union && t.rec.uptr
	}
	d, ok1 := union(c.args[0])
	s, ok2 := union(c.args[1])
	if !ok1 || !ok2 || g.mirror(d.ty().unqual()) != g.mirror(s.ty().unqual()) || !noEffects(c.args[2]) {
		return "", false
	}
	dl, sl := g.tlv(d, true).x, g.tlv(s, true).x
	g.p("%s = %s", dl, sl)
	return fmt.Sprintf("c23.UnionMoveRef(&%s.p, &%s.p)", dl, sl), true
}

func (g *gen) tcall(c *call) string {
	g.refFunc = true
	var fn string
	direct := false
	callee := c.ft
	cargs := c.args
	virtual := false
	if st := ccCall(c, ccSetTable); st != nil {
		return g.setTableCode(st)
	}
	if cls, slot, ok := virtualCallee(c.fn); ok {
		// A virtual call: of a method of the object as its class's
		// interface, which has the arguments but this.
		fn = g.virtualCall(c.args[0], cls, slot)
		direct = true
		callee = slotType(cls, slot)
		cargs = c.args[1:]
		virtual = true
	}
	lib, isLib := g.libcCallee(c)
	thin := ""
	if isLib {
		thin = thinLibc[lib]
		if lib == "__cc_union_move" {
			if code, ok := g.unionMove(c); ok {
				return code
			}
		}
		if lib == "calloc" {
			return g.retype(fmt.Sprintf("c23.AllocRaw(c23.MulSize(uint64(%s), uint64(%s)))", g.rv(c.args[0]), g.rv(c.args[1])), voidPtr, g.gt(c.ft.ret))
		}
	}
	if d, ok := c.fn.(*decay); ok {
		if v, ok := d.x.(*varRef); ok && v.sym.kind == symFunc {
			if thin == "" {
				fn = g.funcName(v.sym, c.p)
			}
			direct = true
			if t := g.calleeType(v.sym); t != nil {
				callee = t.fn
			}
		}
	}
	if thin != "" {
		// On Go's pointers: each as an unsafe.Pointer.
		var args []string
		for i, a := range c.args {
			v := g.rv(a)
			if at := a.ty(); at.isPtr() || at.kind == kNullptr {
				v = g.vptr(v, at)
			} else if i < len(callee.params) {
				// (The library's size_t has 64 bits everywhere:
				// libcConv.)
				v = libcConv(g.tconv(v, a.ty(), callee.params[i]), callee.params[i], true)
			}
			args = append(args, v)
		}
		code := fmt.Sprintf("%s(%s)", thin, strings.Join(args, ", "))
		if c.ft.ret.isPtr() {
			return g.retype(code, voidPtr, g.gt(c.ft.ret))
		}
		return libcConv(code, c.ft.ret, false)
	}
	if !direct || fn == "" {
		return g.tcallPtr(c)
	}
	libGo := direct && !virtual && isLibcGo(fn)
	var args []string
	var sret string
	if into := g.u.callInto[c]; into != nil {
		// C++: the object the call constructs.
		sret = taddr(g.tlv(into, true).x)
		if !isSimple(sret) {
			t := g.tmp(g.gt(c.ft.ret))
			g.p("%s = %s", t, sret)
			sret = t
		}
	} else if c.ft.ret.kind == kStruct {
		t := g.tmp(g.mirror(c.ft.ret))
		sret = "&" + t
	}
	if sret != "" {
		if libGo {
			args = append(args, "(*c23.Void)(unsafe.Pointer("+sret+"))")
		} else {
			args = append(args, sret)
		}
	}
	for i, a := range cargs {
		v := g.rv(a)
		at := a.ty()
		isP := at.isPtr() || at.kind == kNullptr || at.kind == kStruct || at.kind == kArray
		switch {
		case at.kind == kStruct && i >= len(callee.params):
			// By value, in variable arguments: a copy.
			v = fmt.Sprintf("c23.ByValue{P: c23.Copy(%s, %d)}", g.vptr(v, at), at.sizeof())
		case libGo && isP && isLib && libcTyped[lib] && i < len(callee.params) && at.kind != kStruct:
			// The library's, with the type that C gives it.
			v = g.retype(v, g.gt(at), g.libcPtr(callee.params[i]))
		case libGo && isP:
			// The library's: any pointer.
			v = g.vptr(v, at)
		case libGo:
			if i < len(callee.params) {
				v = libcConv(abiConvert(v, a, callee.params[i]), callee.params[i], true)
			}
		case i < len(callee.params):
			pt := callee.params[i]
			if isP {
				v = g.retype(v, g.gt(at), g.gt(pt))
			} else if callee != c.ft {
				v = abiConvert(v, a, pt)
			}
		case !callee.variadic && (callee.proto || len(callee.params) > 0):
			continue // an extra argument: ignored
		case at.isPtr() || at.kind == kNullptr || at.kind == kArray:
			v = g.vptr(v, at) // in variable arguments: any pointer is one type
		}
		if !direct && !isSimple(v) && !isPure(v) {
			t := g.tmp(g.gt(at))
			g.p("%s = %s", t, v)
			v = t
		}
		args = append(args, v)
	}
	code := fmt.Sprintf("%s(%s)", fn, strings.Join(args, ", "))
	rt := c.ft.ret
	switch {
	case sret != "":
		g.p("%s", code)
		return sret
	case rt.kind == kVoid:
		return code
	case libGo && isLib && libcTyped[lib] && rt.isPtr():
		return g.retype(code, g.libcPtr(callee.ret), g.gt(rt))
	case libGo && (rt.isPtr() || rt.kind == kNullptr):
		return g.retype(code, voidPtr, g.gt(rt))
	case libGo:
		return libcConv(code, callee.ret, false)
	case rt.isPtr() || rt.kind == kNullptr:
		return g.retype(code, g.gt(callee.ret), g.gt(rt))
	case callee != c.ft && !compatible(callee.ret.unqual(), rt.unqual()):
		switch {
		case callee.ret.kind == kVoid:
			g.p("%s", code)
			return g.zero(rt)
		case rt.kind == kBool && callee.ret.isInteger():
			return fmt.Sprintf("uint8(%s)", code)
		case rt.isScalar() && callee.ret.isScalar():
			return convertCode(code, callee.ret, rt)
		}
	}
	return code
}

// varAddr matches a variable's address, converted to another pointer
// type or not.
var varAddr = regexp.MustCompile(`^(?:&\w+|\(\*[\w.]+\)\(unsafe\.Pointer\(&\w+\)\))$`)

// isVarAddr reports whether v is a variable's address, which a call's
// argument can be as it is: it has no effects to order. (The compiler
// can then keep the variable on the stack when the function that is
// called through the pointer does not keep it: escape bits,
// doc/gd/escape-bits.md, take &x and &x converted, not a variable that
// holds it.)
func isVarAddr(v string) bool { return varAddr.MatchString(v) }

// tcallPtr is the call c through a pointer to a function: with every
// pointer an unsafe.Pointer (erasedSig).
func (g *gen) tcallPtr(c *call) string {
	if f := constFunc(c.fn); f != nil && sameType(f.sym.t, &ctype{kind: kFunc, fn: c.ft}) {
		// A constant pointer to a function: the function.
		d := *c
		d.fn = &decay{node{ptrTo(f.sym.t), c.p}, f}
		return g.tcall(&d)
	}
	fp := g.vptr(g.rv(c.fn), c.fn.ty())
	if g.typedCall(c.ft) && len(c.args) == len(c.ft.params) && g.u.callInto[c] == nil {
		// The function itself, if it is of the call's type: the
		// arguments as they are.
		typed := true
		for i, a := range c.args {
			if g.gt(a.ty()) != g.gt(c.ft.params[i]) {
				typed = false
			}
		}
		if typed {
			var args []string
			for _, a := range c.args {
				v := g.rv(a)
				if !isSimple(v) && !isPure(v) && !isVarAddr(v) {
					// C evaluates the arguments before the call.
					t := g.tmp(g.gt(a.ty()))
					g.p("%s = %s", t, v)
					v = t
				}
				args = append(args, v)
			}
			sig := g.funcSig(c.ft, nil)
			return fmt.Sprintf("c23.AsFunc[%s](c23.Typed(%s, c23.FuncTypeOf[%s](), %s))(%s)", sig, fp, sig, g.typedSlow(c.ft, sig), strings.Join(args, ", "))
		}
	}
	var args []string
	var sret, result string
	words := retWords(c.ft.ret)
	if c.ft.variadic || !c.ft.proto && len(c.ft.params) == 0 {
		words = ""
	}
	if words != "" {
		if into := g.u.callInto[c]; into != nil {
			sret = taddr(g.tlv(into, true).x)
			if !isSimple(sret) {
				t := g.tmp(g.gt(c.ft.ret))
				g.p("%s = %s", t, sret)
				sret = t
			}
		}
		result = g.tmp(words)
	} else if into := g.u.callInto[c]; into != nil {
		sret = taddr(g.tlv(into, true).x)
		if !isSimple(sret) {
			t := g.tmp(g.gt(c.ft.ret))
			g.p("%s = %s", t, sret)
			sret = t
		}
	} else if c.ft.ret.kind == kStruct {
		sret = "&" + g.tmp(g.mirror(c.ft.ret))
	}
	if sret != "" && words == "" {
		args = append(args, "(*c23.Void)(unsafe.Pointer("+sret+"))")
	}
	for _, a := range c.args {
		v := g.rv(a)
		at := a.ty()
		if g.et(at) == voidPtr {
			v = g.vptr(v, at)
		}
		if x, ok := strings.CutPrefix(v, "(*c23.Void)(unsafe.Pointer("); ok && strings.HasSuffix(x, "))") && at.kind == kStruct && at.rec.complete && at.sizeof() <= 128 && !nontrivialABI(at) && !isVarAddr(v) {
			// A struct, which is passed as the address of the
			// argument's object: of a copy, a variable of this
			// function's that the compiler can keep on the stack
			// when the function called does not keep its address
			// (escape bits), instead of the object, which goes to
			// the heap for any function it may be passed to. Not
			// of a class that is copied by a constructor or has a
			// destructor: the object passed is then the caller's
			// copy already, which the caller destroys.
			t := g.tmp(g.mirror(at))
			g.p("%s = *%s", t, x[:len(x)-2])
			v = "(*c23.Void)(unsafe.Pointer(&" + t + "))"
		}
		if !isSimple(v) && !isPure(v) && !isVarAddr(v) {
			// C evaluates the arguments before the call.
			t := g.tmp(g.et(at))
			g.p("%s = %s", t, v)
			v = t
		}
		args = append(args, v)
	}
	code := fmt.Sprintf("c23.FuncOf[%s](%s)(%s)", g.erasedSig(c.ft), fp, strings.Join(args, ", "))
	switch rt := c.ft.ret; {
	case words != "":
		g.p("%s = %s", result, code)
		ptr := fmt.Sprintf("c23.RPtr[%s](&%s)", g.mirror(rt), result)
		if sret == "" {
			return ptr
		}
		g.p("*%s = *%s", sret, ptr)
		return sret
	case sret != "":
		g.p("%s", code)
		return sret
	case rt.kind != kVoid && g.et(rt) == voidPtr:
		return g.retype(code, voidPtr, g.gt(rt))
	}
	return code
}

// tallocCall is malloc, calloc or realloc whose result is converted to
// the pointer type to: an allocation whose words begin as those of to's
// elements, pointers where the elements have them and none elsewhere
// (c23.AllocOf). The runtime follows what C stores there after.
func (g *gen) tallocCall(c *call, to *ctype) (string, bool) {
	name, ok := g.libcCallee(c)
	if !ok {
		return "", false
	}
	e := to.elem
	switch e.kind {
	case kVoid, kFunc:
		return "", false
	case kStruct:
		if !e.rec.complete {
			return "", false
		}
	case kArray:
		if e.isVLA() {
			return "", false
		}
	}
	// (A type without pointers too: the runtime then knows that the
	// words hold none, until C stores one.)
	if g.gt(to) != "*"+g.mirror(e) {
		return "", false
	}
	m := g.mirror(e)
	switch name {
	case "malloc":
		return fmt.Sprintf("c23.AllocOf[%s](uint64(%s))", m, g.rv(c.args[0])), true
	case "calloc":
		return fmt.Sprintf("c23.AllocOf[%s](c23.MulSize(uint64(%s), uint64(%s)))", m, g.rv(c.args[0]), g.rv(c.args[1])), true
	case "realloc":
		return fmt.Sprintf("c23.ReallocOf1[%s](%s, uint64(%s))", m, g.retype(g.rv(c.args[0]), g.gt(c.args[0].ty()), "*"+m), g.rv(c.args[1])), true
	}
	return "", false
}

// punnedStruct returns q of a member access ((T *)q)->f in which q points
// to a struct other than T and f, an ordinary member of T's, lies within
// q's struct; nil otherwise.
func punnedStruct(e *member) expr {
	d, ok := e.x.(*deref)
	if !ok || e.f.bits >= 0 {
		return nil
	}
	c, ok := d.x.(*cast)
	if !ok || !c.x.ty().isPtr() {
		return nil
	}
	t, s := d.t.unqual(), c.x.ty().elem.unqual()
	if t.kind != kStruct || s.kind != kStruct || t.rec == s.rec {
		return nil
	}
	if t.rec.union || s.rec.union || t.rec.bytes || s.rec.bytes || !t.rec.complete || !s.rec.complete {
		return nil
	}
	if e.f.off+e.t.sizeof() > s.rec.size {
		return nil
	}
	return c.x
}
