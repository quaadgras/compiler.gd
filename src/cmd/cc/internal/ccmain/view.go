// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"fmt"
	"maps"
	"slices"
)

// A program with objects of several types that begin alike, a header with a
// pointer to the next of them, may have a union of them all that nothing is
// ever kept in (Lua's GCObject):
//
//	union GCObject { GCheader gch; union TString ts; struct Table h; ... };
//
// What it has is pointers to one, and what they point to is one of the
// objects, as large as that is. Such a union has no bytes and no value of
// its own (unionPtr): a pointer to it is a pointer to anything, as a void *
// is, and a member that is reached through it is what the pointer points
// to, converted to a pointer to the member, with every check of that
// (record.view).
//
// That is so where no object is of the union's type. If a file has one, a
// variable, a member, an element, a value of it, the union is one like any
// other, in every file of the program.

// viewUnion reports whether r is such a union, by its members: each that
// has a pointer is a struct that begins with one, all of one type, or a
// union like r; or else a union that only aligns it. It has a tag, which is
// what it is called by in the program's other files.
func (r *record) viewUnion() bool {
	return r.cdecl && r.tag != "" && r.unionPtr() && r.headPtr() != nil
}

// headPtr is the type of the pointer that what is in r begins with, or nil.
func (r *record) headPtr() *ctype {
	var head *ctype
	for _, f := range r.fields {
		if f.t.kind != kStruct {
			if hasPointers(f.t) {
				return nil
			}
			continue
		}
		m := f.t.rec
		if m.union && alignUnion(m) {
			continue
		}
		var h *ctype
		if m.union {
			if h = m.headPtr(); h == nil && hasPointers(f.t) {
				return nil
			}
		} else {
			h = firstPtr(f.t)
		}
		switch {
		case h == nil:
			if hasPointers(f.t) {
				return nil
			}
		case head == nil:
			head = h
		case !sameType(head.unqual(), h.unqual()):
			return nil
		}
	}
	return head
}

// firstPtr is the type of the pointer to a struct or union that the struct
// t begins with, or nil.
func firstPtr(t *ctype) *ctype {
	for t.kind == kStruct && !t.rec.union && len(t.rec.fields) > 0 && t.rec.fields[0].bits < 0 {
		t = t.rec.fields[0].t
	}
	if t.isPtr() && t.elem.kind == kStruct {
		return t
	}
	return nil
}

// alignUnion reports whether m is a union of scalars, in which the only
// pointers are to anything.
func alignUnion(m *record) bool {
	for _, f := range m.fields {
		if f.t.kind == kStruct || f.t.kind == kArray || f.t.isPtr() && f.t.elem.kind != kVoid {
			return false
		}
	}
	return true
}

// layoutView is r.layout for a record that the program declares.
func (p *parser) layoutView(r *record) {
	r.noView = p.cxx || p.noViews[noView] || p.noViews[r.tag]
	r.layout()
	if r.viewable && p.cxx {
		p.viewValue(r)
	}
	if !r.viewable {
		for _, f := range r.fields {
			p.byValue(f.t)
		}
	}
}

// byValue notes that there is an object of type t.
func (p *parser) byValue(t *ctype) {
	for t.kind == kArray {
		t = t.elem
	}
	if t.kind == kStruct && t.rec.viewable {
		p.viewValue(t.rec)
	}
}

func (p *parser) viewValue(r *record) {
	if p.u.viewValues == nil {
		p.u.viewValues = map[string]bool{}
	}
	p.u.viewValues[r.tag] = true
}

// noView stands for every union, in the names of those that are no views.
const noView = "*"

// viewsUsed are the names of the unions that are views in u.
func (u *unit) viewsUsed() []string {
	m := map[string]bool{}
	for _, t := range u.records {
		if t.kind == kStruct && t.rec.view {
			m[t.rec.tag] = true
		}
	}
	return slices.Sorted(maps.Keys(m))
}

// viewsDisagree returns the unions that are views in one unit and the types
// of objects in another.
func viewsDisagree(infos []*unitInfo) map[string]bool {
	var both []string
	vals := map[string]bool{}
	for _, in := range infos {
		for _, n := range in.ViewValues {
			vals[n] = true
		}
	}
	for _, in := range infos {
		for _, n := range in.Views {
			if vals[n] {
				both = append(both, n)
			}
		}
	}
	if both == nil {
		return nil
	}
	return vals
}

// viewMember is the member e of a union that is a view, of which the
// program uses the first n bytes, or all of it if n is 0: what the pointer
// to the union points to, as the member. The object may be allocated without
// all of the member (a closure without its last array, Lua's).
func (g *gen) viewMember(e *member, n int64) string {
	var p string
	if d, ok := e.x.(*deref); ok {
		p = g.unsafePtr(g.rv(d.x), d.x.ty())
	} else {
		p = "unsafe.Pointer(" + taddr(g.tlv(e.x, false).x) + ")"
	}
	p = fmt.Sprintf("(*%s)(%s)", g.mirror(e.t), p)
	if e.t.kind == kStruct && !e.t.rec.view {
		if n > 0 && n < e.t.sizeof() {
			p = fmt.Sprintf("c23.FirmTo(%s, %d)", p, n)
		}
	}
	return "(*" + p + ")"
}

// viewField is e, a member of a member (and so on) of what a pointer to a
// union that is a view points to: at its offset from there, so that only it
// is asked about. What is there may be another of the union's members, which
// has the same thing at that place and other things after it (cl->c.isC,
// which says whether cl is a CClosure).
func (g *gen) viewField(e *member) (string, bool) {
	if e.t.kind == kArray || e.f.bits >= 0 {
		return "", false
	}
	off := int64(0)
	for m := e; ; {
		if m.f.bits >= 0 {
			return "", false
		}
		off += m.f.off
		if t := m.x.ty(); t.kind != kStruct || !isLvalue(m.x) {
			return "", false
		}
		if d, ok := m.x.(*deref); ok {
			if !m.x.ty().rec.view {
				return "", false
			}
			p := g.unsafePtr(g.rv(d.x), d.x.ty())
			if off != 0 {
				p = fmt.Sprintf("unsafe.Add(%s, %d)", p, off)
			}
			g.mirror(m.x.ty())
			return fmt.Sprintf("(*(*%s)(%s))", g.mirror(e.t), p), true
		}
		x, ok := m.x.(*member)
		if !ok {
			return "", false
		}
		m = x
	}
}
