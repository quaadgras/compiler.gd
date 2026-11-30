// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

// Structured bindings: auto [a, b] = e declares an object that no name
// finds, initialized with e, and a and b, which are names for its
// elements (an array's), its members (a class's) or what get<0> and get<1>
// give (a std::tuple's, whose elements are its bases' members).

// bindingAhead reports whether a structured binding's names are next,
// after the specifiers s.
func (p *parser) bindingAhead(s specs) bool {
	if !p.cxx || s.t != nil || !s.auto {
		return false
	}
	i := 0
	if p.is("&") || p.is("&&") {
		i = 1
	}
	return p.isAt(i, "[") && p.peekAt(i+1).kind == tkIdent && (p.isAt(i+2, ",") || p.isAt(i+2, "]"))
}

// bindingNames parses a structured binding's declarator: the name and the
// type of the object, and the names that are bound.
func (p *parser) bindingNames(s specs, at pos) (name string, t *ctype, names []string) {
	t = p.baseOr(s)
	switch {
	case p.accept("&"):
		t = refTo(t, 1)
	case p.accept("&&"):
		t = refTo(t, 2)
	}
	p.expect("[")
	for {
		names = append(names, p.ident())
		p.attributes()
		if !p.accept(",") {
			break
		}
	}
	p.expect("]")
	p.nbind++
	return "__bind" + itoa(int64(p.nbind)), t, names
}

// varDeclarator parses the declarator of a variable, after its
// specifiers s: bound is the names that it binds, if it is a structured
// binding, whose object's name and type are the others.
func (p *parser) varDeclarator(s specs) (name string, t *ctype, a attrs, bound []string) {
	if p.bindingAhead(s) {
		name, t, bound = p.bindingNames(s, p.here())
		return name, t, a, bound
	}
	name, t, a = p.declarator(p.baseOr(s))
	return name, t, a, nil
}

// bindNames declares names as the elements or members of the object sym.
func (p *parser) bindNames(sym *symbol, names []string, at pos) {
	ot := sym.t
	if ot.isRef() {
		ot = ot.elem
	}
	p.complete(ot)
	var get func(obj expr, i int, at pos) expr
	n := 0
	switch {
	case ot.kind == kArray:
		n = int(ot.n)
		get = func(obj expr, i int, at pos) expr {
			return p.derefOf(&binary{node{ptrTo(ot.elem), at}, "+", p.rvalue(obj), p.intc(int64(i), tLong, at)}, at)
		}
	case ot.kind == kStruct && ot.rec.inst != nil && ot.rec.inst.tmpl.name == "tuple" && inStd(ot.rec.inst.tmpl):
		var elems []*ctype
		for t := ot; len(t.rec.inst.args) > 0; {
			elems = append(elems, t)
			ci := classOf(t)
			if ci == nil || len(ci.bases) != 1 {
				break
			}
			t = ci.bases[0].t
			p.complete(t)
		}
		n = len(elems)
		get = func(obj expr, i int, at pos) expr {
			return p.memberOf(p.baseObject(obj, elems[i].qualified(ot.q), at), "__h", at)
		}
	case ot.kind == kStruct:
		// The members, which are all of the class or all of one base.
		ct := ot
		fields := func() (fs []*field) {
			for _, f := range ct.rec.fields {
				if !f.base && !f.vptr && f.name != "" {
					fs = append(fs, f)
				}
			}
			return fs
		}
		fs := fields()
		for len(fs) == 0 && classOf(ct) != nil && len(classOf(ct).bases) == 1 {
			ct = classOf(ct).bases[0].t
			p.complete(ct)
			fs = fields()
		}
		n = len(fs)
		get = func(obj expr, i int, at pos) expr { return p.memberOf(obj, fs[i].name, at) }
	default:
		p.errorAt(at, "cannot bind the elements of a %s", ot)
	}
	if n != len(names) {
		p.errorAt(at, "%d names for the %d elements of a %s", len(names), n, ot)
	}
	for i, name := range names {
		b := &symbol{name: name, src: name, kind: symVar, p: at, sc: p.sc, owner: p.fn, defined: true, used: true}
		b.bind = func(at pos) expr { return get(p.useVar(sym, at), i, at) }
		b.t = b.bind(at).ty()
		if p.sc.vars[name] != nil && !p.sc.vars[name].tagName {
			p.errorAt(at, "redefinition of %q", name)
		}
		p.sc.vars[name] = b
	}
}

// inStd reports whether the template tm is of namespace std.
func inStd(tm *template) bool {
	return tm.sc != nil && tm.sc.kind == skNamespace && tm.sc.name == "std"
}

// useVar is the use of the variable sym: captured, in a lambda that it is
// not a variable of.
func (p *parser) useVar(sym *symbol, at pos) expr {
	sym.used = true
	if p.lambda != nil && !sym.global && sym.owner != p.fn && (sym.owner != nil || sym.capInit != nil) {
		return p.captured(sym, at)
	}
	return p.unref(&varRef{node{sym.t, at}, sym})
}
