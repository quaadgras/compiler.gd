// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"fmt"
	"strings"
)

// A pointer that steps along an array is left one past the array's end
// (for (i = 0; i < n; i++, p++)), and a program may ask for the address
// after an object that nothing follows (right = &left[1]). Where the
// program has an allocator of its own, in one block of malloc's, another
// object is there, of another type. The conversion of the address would
// claim that object's memory for the pointer's type (runtime/cclaim.go),
// and take away the pointers to it, though the program never uses the
// address.
//
// So what is added to a pointer and put in a local variable is converted
// without taking memory from what it holds (c23.ConvSoft), and is converted
// as any other pointer is where the variable is used for more than its
// address, if the first conversion gave a pointer that cannot be
// (c23.Firm). Every pointer that something is loaded or stored through has
// been checked as before.

// softPtr reports whether x is a local variable that is such a pointer.
func (g *gen) softPtr(x expr) bool {
	v, ok := x.(*varRef)
	if !ok || v.sym.kind != symVar || !g.softType(v.sym) {
		return false
	}
	s := v.sym
	return s.stepped || s.init != nil && s.init.scalar != nil && isPtrArith(s.init.scalar)
}

// softType reports whether the variable s may be one, by what it is.
func (g *gen) softType(s *symbol) bool {
	if s.global || s.addr || !s.t.isPtr() || s.t.isRef() || s.t.q&(qAtomic|qVolatile) != 0 || target.ilp32() || isCxxFile(g.u.file) {
		return false
	}
	e := s.t.elem
	return e.kind != kVoid && e.kind != kFunc && !e.isVLA() && e.isComplete() && hasPointers(e)
}

// isPtrArith reports whether x is p + n, p - n or &p[n].
func isPtrArith(x expr) bool {
	for {
		switch e := x.(type) {
		case *cast:
			if !e.t.isPtr() || !e.x.ty().isPtr() {
				return false
			}
			x = e.x
			continue
		case *addrOf:
			d, ok := e.x.(*deref)
			if !ok {
				return false
			}
			x = d.x
			continue
		case *binary:
			return (e.op == "+" || e.op == "-") && e.x.ty().isPtr() && e.y.ty().isInteger()
		}
		return false
	}
}

// noteStep notes that the variable x is given the pointer that an addition
// makes.
func noteStep(x expr) {
	if v, ok := x.(*varRef); ok {
		v.sym.stepped = true
	}
}

// soften is the code v of a pointer that is put in the variable x, with
// the conversion of a sum made a soft one, if x is a softPtr.
func (g *gen) soften(x expr, v string) string {
	if !g.softPtr(x) {
		return v
	}
	m := g.mirror(x.ty().elem)
	pre := "(*" + m + ")(unsafe.Add("
	if !strings.HasPrefix(v, pre) || !strings.HasSuffix(v, "))") || !balanced(v[len(pre):len(v)-2]) {
		return v
	}
	return "(*" + m + ")(c23.Soft(unsafe.Add(" + v[len(pre):] + ")"
}

// firm is the code v of the pointer x that something is loaded or stored
// through: x if it can be. If it cannot, because the memory was claimed for
// another type since x was made (cEnd), it is converted again: that claim
// may have been of an address that the program made and never used (an array
// of no elements at the end of another object), and the memory is x's
// still. An access through a pointer that was just converted needs none.
//
// An access to a member needs no more of the struct than up to the member's
// end (firmTo): a program may allocate only so much of it (SQLite's Expr,
// with no children).
func (g *gen) firm(x expr, v string) string {
	if target.ilp32() || isCxxFile(g.u.file) || g.refs != nil || strings.HasPrefix(v, "c23.Firm") {
		return v
	}
	t := x.ty()
	if !t.isPtr() || t.isRef() || t.q&qAtomic != 0 {
		return v
	}
	e := t.elem
	if e.kind == kVoid || e.kind == kFunc || e.isVLA() || !e.isComplete() || e.sizeof() == 0 || g.gt(t) != "*"+g.mirror(e) {
		return v
	}
	for {
		switch y := x.(type) {
		case *cast:
			if !y.x.ty().isPtr() || g.gt(y.x.ty()) != g.gt(y.t) {
				return v
			}
			x = y.x
			continue
		case *varRef, *member, *deref, *call, *cond, *assign, *incDec:
			if n := g.firmTo; n > 0 && n < e.sizeof() {
				return fmt.Sprintf("c23.FirmTo(%s, %d)", v, n)
			}
			return "c23.Firm(" + v + ")"
		}
		return v
	}
}

// tlvIn is tlv of x, an object of which the program uses the first n bytes.
func (g *gen) tlvIn(x expr, n int64, forAddr bool) lval {
	was := g.firmTo
	defer func() { g.firmTo = was }()
	g.firmTo = 0
	switch x := x.(type) {
	case *deref:
		g.firmTo = n
	case *member:
		// (tlv adds where x is in what it is a member of.)
		if x.f.bits < 0 {
			g.firmTo = n
		}
	}
	return g.tlv(x, forAddr)
}

// rvAddr is the value of the pointer e where only the address counts.
func (g *gen) rvAddr(e expr) string {
	if g.softPtr(e) {
		return g.load(g.tlv(e, false))
	}
	return g.rv(e)
}
