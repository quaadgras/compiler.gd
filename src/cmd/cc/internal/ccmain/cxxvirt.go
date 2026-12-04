// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"fmt"
	"internal/buildcfg"
	"strings"
)

// Virtual functions as the methods of Go interfaces (doc/gd/cxx.md,
// runtime/cvirt.go).
//
// A class with virtual functions has an interface, whose methods are
// the entries of its table by number (V0000, V0001, ...), each of the
// type of the function that first had the entry, without this. The
// methods of a derived class's interface begin with its base's, so the
// table of the derived class is one of the base's interface too: a
// call names the method by its number in the class that the call is of.
//
// A table is the itab of that interface and a type of Go's that is the
// class's struct by another name (or the struct of the base that a part
// of the object is, for the tables of the bases after the first), which
// has the entries for methods: each calls the function of the class
// that the entry is, with the receiver for this. The word of an object
// that says its class holds the itab, a *c23.VTable; a constructor
// stores it with c23.SetTable, and a virtual call is
//
//	c23.Virtual[vt_struct_Shape](unsafe.Pointer(p)).V0002(args)
//
// What makes that safe is in the runtime: the word is sealed.
//
// The parser writes the two as calls of functions that only the
// generator knows, __cc_set_table and __cc_virtual, so that everything
// between them sees calls with arguments.

// ifaceTables reports whether virtual functions are methods of
// interfaces. Not on wasm, where an interface value is not two words
// of memory that a table and an object can be made into: there a table
// is an array of pointers to functions, as it was.
func ifaceTables() bool { return buildcfg.GOARCH != "wasm" }

// vtInfo is what a table of virtual functions is, beside its symbol.
type vtInfo struct {
	cls   *ctype    // the class whose interface the table is of, and whose struct the objects that have it are
	funcs []*symbol // its entries, where it is defined (fillVtable)
}

const (
	ccSetTable = "__cc_set_table"
	ccVirtual  = "__cc_virtual"
)

// ccFunc is the function name that only the generator knows.
func (p *parser) ccFunc(name string) expr {
	if p.ccFuncs == nil {
		p.ccFuncs = map[string]*symbol{}
	}
	s := p.ccFuncs[name]
	if s == nil {
		ft := &funcType{ret: ptrTo(tVoid), proto: true, variadic: true}
		s = &symbol{name: name, kind: symFunc, t: &ctype{kind: kFunc, fn: ft}, global: true, linkage: 'e', used: true}
		p.ccFuncs[name] = s
	}
	return &decay{node{ptrTo(s.t), s.p}, &varRef{node{s.t, s.p}, s}}
}

// setTable stores the table vt in the word that this points to.
func (p *parser) setTable(this expr, vt *symbol, at pos) expr {
	vt.used = true
	fn := p.ccFunc(ccSetTable)
	ft := fn.(*decay).x.(*varRef).sym.t.fn
	return &call{node{tVoid, at}, fn, ft, []expr{this, &varRef{node{vt.t, at}, vt}}}
}

// virtualOf is the entry slot of the table of the object that this
// points to, a pointer to a class with virtual functions: what a call
// calls.
func (p *parser) virtualOf(this expr, slot int, at pos) expr {
	fn := p.ccFunc(ccVirtual)
	ft := fn.(*decay).x.(*varRef).sym.t.fn
	return &call{node{ptrTo(tVoid), at}, fn, ft, []expr{this, p.intc(int64(slot), tLong, at)}}
}

// ccCall reports whether e is a call of the function name that only
// the generator knows, and returns the call.
func ccCall(e expr, name string) *call {
	c, ok := e.(*call)
	if !ok {
		return nil
	}
	d, ok := c.fn.(*decay)
	if !ok {
		return nil
	}
	if v, ok := d.x.(*varRef); ok && v.sym.kind == symFunc && v.sym.name == name {
		return c
	}
	return nil
}

// virtualCallee reports whether fn, what a call calls, is an entry of
// an object's table, and returns the class that the call is of and the
// entry's number.
func virtualCallee(fn expr) (cls *ctype, slot int, ok bool) {
	if c, isCast := fn.(*cast); isCast {
		fn = c.x
	}
	c := ccCall(fn, ccVirtual)
	if c == nil {
		return nil, 0, false
	}
	t := c.args[0].ty()
	if !t.isPtr() || classOf(t.elem) == nil {
		return nil, 0, false
	}
	return t.elem.unqual(), int(c.args[1].(*intConst).v), true
}

// slotFunc is the function that first had the entry slot of the table
// of the class t: the entry's type is its type, in every class that is
// derived from the one that declared it.
func slotFunc(t *ctype, slot int) *symbol {
	ci := classOf(t)
	for ci.primary != nil {
		bc := classOf(ci.primary.t)
		if bc == nil || len(bc.vfuncs) <= slot {
			break
		}
		ci = bc
	}
	return ci.vfuncs[slot]
}

// slotType is the type of the entry slot of the table of the class t,
// as a method's: without this.
func slotType(t *ctype, slot int) *funcType {
	ft := *slotFunc(t, slot).t.fn
	ft.params = ft.params[1:]
	if len(ft.names) > 0 {
		ft.names = ft.names[1:]
	}
	ft.recv = nil
	ft.proto = true
	return &ft
}

// vtIface is the Go interface of the virtual functions of the class t,
// which it declares the first time.
func (g *gen) vtIface(t *ctype) string {
	name := g.o.prefix + "vt_" + strings.TrimPrefix(g.mirror(t), g.o.prefix)
	if g.vtIfaces == nil {
		g.vtIfaces = map[string]bool{}
	}
	if g.vtIfaces[name] {
		return name
	}
	g.vtIfaces[name] = true
	ci := classOf(t)
	var b strings.Builder
	what := t.rec.tag
	fmt.Fprintf(&b, "// %s are the virtual functions of C++'s %s, by their places in its table.\ntype %s interface {\n", name, what, name)
	for i := range ci.vfuncs {
		fmt.Fprintf(&b, "\tV%04d%s\n", i, strings.TrimPrefix(g.funcSig(slotType(t, i), nil), "func"))
	}
	b.WriteString("}\n\n")
	g.types.WriteString(b.String())
	if g.o.unit != "" {
		// Every unit that calls the class's virtual functions, or
		// has a table of them, must have the same ones: the
		// interface is the package's, by its name.
		var sig strings.Builder
		sig.WriteString("virtual")
		for i := range ci.vfuncs {
			fmt.Fprintf(&sig, "; %s", g.sigType(&ctype{kind: kFunc, fn: slotType(t, i)}, false))
		}
		g.info.sig(name, sig.String())
	}
	return name
}

// virtualCall is what a call of the entry slot of the table of the
// object that this points to calls, a pointer to the class cls: the
// method of the object as its class's interface.
func (g *gen) virtualCall(this expr, cls *ctype, slot int) string {
	return fmt.Sprintf("c23.Virtual[%s](unsafe.Pointer(%s), %d).V%04d", g.vtIface(cls), g.rv(this), len(classChain(cls))-1, slot)
}

// classChain is the classes that the class t's table begins with the
// tables of: the base that it begins with, that one's, and so on, the
// first base first and t last.
func classChain(t *ctype) []*ctype {
	var chain []*ctype
	for t != nil {
		chain = append([]*ctype{t.unqual()}, chain...)
		ci := classOf(t)
		if ci == nil || ci.primary == nil || classOf(ci.primary.t) == nil || len(classOf(ci.primary.t).vfuncs) == 0 {
			break
		}
		t = ci.primary.t
	}
	return chain
}

// setTableCode is the call c of __cc_set_table.
func (g *gen) setTableCode(c *call) string {
	vt := c.args[1].(*varRef).sym
	return fmt.Sprintf("c23.SetTable(unsafe.Pointer(%s), %s)", g.rv(c.args[0]), g.tglobalName(vt))
}

// tglobalName is the Go name of the variable s of the file's scope,
// declared if it was not.
func (g *gen) tglobalName(s *symbol) string {
	if def := g.ext[s.name]; def != nil && s.linkage == 'e' {
		s = def
	}
	if !g.vtDeclared[s] {
		g.vtableVar(s)
	}
	return g.names[s]
}

// vtableVar declares the table s, and defines it if the unit has its
// entries: the type whose methods they are, and the itab.
func (g *gen) vtableVar(s *symbol) {
	if g.vtDeclared == nil {
		g.vtDeclared = map[*symbol]bool{}
	}
	if g.vtDeclared[s] {
		return
	}
	g.vtDeclared[s] = true
	name := g.names[s]
	if s.vt.funcs == nil {
		// Another unit's.
		fmt.Fprintf(&g.vars, "var %s *c23.VTable\n", name)
		return
	}
	cls := s.vt.cls
	iface := g.vtIface(cls)
	recvT := g.mirror(cls)
	vr := g.o.prefix + "vr_" + strings.TrimPrefix(name, g.o.prefix)
	var b strings.Builder
	fmt.Fprintf(&b, "// %s is a %s whose methods are the entries of the table %s.\ntype %s %s\n\n", vr, recvT, s.name, vr, recvT)
	for i, e := range s.vt.funcs {
		ift := slotType(cls, i)
		var ps, args []string
		res := ""
		if ift.ret.kind == kStruct {
			ps = append(ps, "sret "+g.gt(ift.ret))
			args = append(args, "sret")
		} else if ift.ret.kind != kVoid {
			res = " " + g.gt(ift.ret)
		}
		args = append(args, "")
		thisAt := len(args) - 1
		for j, pt := range ift.params {
			ps = append(ps, fmt.Sprintf("a%d %s", j+1, g.gt(pt)))
			args = append(args, fmt.Sprintf("a%d", j+1))
		}
		if ift.variadic {
			ps = append(ps, "va ...any")
			args = append(args, "va...")
		}
		if g.o.unit != "" {
			b.WriteString("//go:dupok\n")
		}
		fmt.Fprintf(&b, "func (this *%s) V%04d(%s)%s {\n", vr, i, strings.Join(ps, ", "), res)
		if e.pure {
			b.WriteString("\tpanic(\"pure virtual function called\")\n}\n\n")
			continue
		}
		eft := e.t.fn
		if t := g.calleeType(e); t != nil {
			eft = t.fn
		}
		// this: the object, as what the function takes it for. A
		// function of the class, or of a base that the object
		// begins with, takes the object; a thunk moves the pointer
		// itself.
		switch pt := g.gt(eft.params[0]); {
		case pt == voidPtr:
			args[thisAt] = "(*c23.Void)(unsafe.Pointer(this))"
		case pt == "*"+recvT:
			args[thisAt] = "(*" + recvT + ")(this)"
		default:
			args[thisAt] = "c23.As[" + strings.TrimPrefix(pt, "*") + "](unsafe.Pointer(this))"
		}
		for j, pt := range ift.params {
			if j+1 < len(eft.params) {
				if want := g.gt(eft.params[j+1]); want != g.gt(pt) {
					args[thisAt+1+j] = g.retype(args[thisAt+1+j], g.gt(pt), want)
				}
			}
		}
		code := fmt.Sprintf("%s(%s)", g.funcName(e, e.p), strings.Join(args, ", "))
		switch {
		case res == "":
			fmt.Fprintf(&b, "\t%s\n", code)
		case g.gt(eft.ret) != g.gt(ift.ret) && eft.ret.isPtr():
			// The function's own result is a pointer to a class
			// derived from the one that the entry's is to.
			fmt.Fprintf(&b, "\treturn c23.As[%s](unsafe.Pointer(%s))\n", strings.TrimPrefix(g.gt(ift.ret), "*"), code)
		default:
			fmt.Fprintf(&b, "\treturn %s\n", code)
		}
		b.WriteString("}\n\n")
	}
	g.funcs.WriteString(b.String())
	g.uses["c23"] = true
	make := fmt.Sprintf("c23.NewTable(%s((*%s)(nil)), (*%s)(nil)", iface, vr, recvT)
	chain := classChain(cls)
	if len(chain) > 29 {
		g.errorf(s.p, "the class %s has virtual functions and is derived from more than 28 classes, one from the other", cls.rec.tag)
	}
	for _, c := range chain {
		make += fmt.Sprintf(", c23.Class[%s]()", g.vtIface(c))
	}
	make += ")"
	if g.o.unit != "" {
		// (A unit's variables have no initializers that run: unitInits.)
		fmt.Fprintf(&g.vars, "var %s *c23.VTable\n", name)
		fmt.Fprintf(&g.prelude, "if %s == nil {\n%s = %s\n}\n%s", name, name, make, initSplit)
	} else {
		fmt.Fprintf(&g.vars, "var %s = %s\n", name, make)
	}
}
