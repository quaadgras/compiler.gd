// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

// Braced initializer lists where an expression is: return {a, b},
// f({1, 2}), x = {}, and within one another.

// An initList is a braced list: not a value, but what initializes the
// object, parameter or result that takes it.
type initList struct {
	node
	args  []expr
	names []string // C++20 designators (.name = value), if it has them: the member each element initializes
}

// braceList parses a braced initializer list, at its "{".
func (p *parser) braceList() *initList {
	at := p.here()
	p.next()
	if p.is(".") && p.peekAt(1).kind == tkIdent && (p.isAt(2, "=") || p.isAt(2, "{")) {
		// Designated initializers: of an aggregate's members, by name.
		l := &initList{node: node{tVoid, at}}
		for p.accept(".") {
			l.names = append(l.names, p.ident())
			if p.accept("=") && !p.is("{") {
				l.args = append(l.args, p.assignment())
			} else {
				l.args = append(l.args, p.braceList())
			}
			if !p.accept(",") {
				break
			}
		}
		p.expect("}")
		return l
	}
	return &initList{node: node{tVoid, at}, args: p.exprList("}")}
}

// ilElem is the element type of t, if t is a std::initializer_list.
func ilElem(t *ctype) *ctype {
	if t.kind != kStruct || t.rec.inst == nil || t.rec.tag != "initializer_list" {
		return nil
	}
	if sc := t.rec.sc; sc == nil || sc.name != "std" {
		return nil
	}
	if args := t.rec.inst.args; len(args) == 1 && args[0].t != nil {
		return args[0].t
	}
	return nil
}

// listCtor is the constructor of the class t that takes a
// std::initializer_list whose elements the list l can initialize, and
// its element type: nil if t has none.
func (p *parser) listCtor(t *ctype, l *initList) (*symbol, *ctype) {
	if len(l.args) == 0 {
		// {} is the default constructor's, if there is one.
		for _, s := range ctors(t) {
			if s.tmpl == nil && !s.deleted && len(s.t.fn.params) == 1 {
				return nil, nil
			}
		}
	}
	for _, s := range ctors(t) {
		if s.tmpl != nil || len(s.t.fn.params) < 2 {
			continue
		}
		pt := s.t.fn.params[1]
		if pt.isRef() {
			pt = pt.elem
		}
		et := ilElem(pt.unqual())
		if et == nil {
			continue
		}
		ok := true
		for i := 2; i < len(s.t.fn.params); i++ {
			if i >= len(s.t.fn.defaults) || s.t.fn.defaults[i].start == 0 {
				ok = false
			}
		}
		for _, a := range l.args {
			if p.convRank(a, et) == rkNone {
				ok = false
			}
		}
		if ok {
			return s, et
		}
	}
	return nil, nil
}

// listRank ranks the conversion of the braced list l to a parameter of
// type pt.
func (p *parser) listRank(l *initList, pt *ctype) int {
	if pt.isRef() {
		if pt.ref == 1 && pt.elem.q&qConst == 0 {
			return rkNone
		}
		// The temporary it makes: T && binds it better than const T &.
		r := p.listRank(l, pt.elem)
		if r != rkNone && pt.ref == 1 {
			r++
		}
		return r
	}
	pt = pt.unqual()
	p.complete(pt)
	switch {
	case pt.kind == kStruct:
		if ilElem(pt) != nil {
			for _, a := range l.args {
				if p.convRank(a, ilElem(pt)) == rkNone {
					return rkNone
				}
			}
			return rkConv
		}
		ci := classOf(pt)
		if ci == nil || !ci.userCtor || ci.noProvided && len(l.args) > 0 && !ci.poly && len(ci.bases) == 0 {
			// An aggregate: its members, in order.
			if args, rest := p.elide(pt, l.args); len(args)+len(rest) > len(pt.rec.fields) && !(len(l.args) == 1 && sameType(l.args[0].ty().unqual(), pt)) {
				return rkNone
			}
			return rkUser
		}
		if s, _ := p.listCtor(pt, l); s != nil {
			return rkUser
		}
		// The constructor's arguments are converted as any call's: each
		// may take a user-defined conversion of its own.
		save, saveT := p.userConv, p.explicitT
		p.userConv, p.explicitT = 0, nil
		s := p.resolve(ctors(pt), nil, l.args, l.p, "", true)
		p.userConv, p.explicitT = save, saveT
		if s == nil || s.deleted {
			return rkNone
		}
		return rkUser
	case pt.kind == kArray:
		return rkUser
	case len(l.args) == 0:
		return rkExact
	case len(l.args) == 1:
		return p.convRank(l.args[0], pt)
	}
	return rkNone
}

// isAggregate reports whether a braced list initializes the class t
// member by member.
func isAggregate(t *ctype) bool {
	if t.kind != kStruct || ilElem(t) != nil {
		return false
	}
	ci := classOf(t)
	return ci == nil || !ci.poly && (!ci.userCtor || ci.noProvided && len(ci.bases) == 0)
}

// elide groups the initializers args of the aggregate t, one for each of
// its members or elements: those of a member that is an aggregate itself
// need no braces of their own ({a, b} for a struct with an array of two).
// What is left over is rest.
func (p *parser) elide(t *ctype, args []expr) (out, rest []expr) {
	var slots []*ctype
	if ci := classOf(t); ci != nil {
		for _, b := range ci.bases {
			// An empty base is an element, though it takes no room.
			if b.f != nil || len(args) == 0 {
				continue
			}
			if l, ok := args[0].(*initList); ok && len(l.args) == 0 {
				args = args[1:]
			}
		}
	}
	if t.kind == kStruct {
		fields := t.rec.fields
		if t.rec.union && len(fields) > 1 {
			fields = fields[:1]
		}
		for _, f := range fields {
			slots = append(slots, f.t)
		}
	}
	for i := 0; len(args) > 0; i++ {
		var et *ctype
		switch {
		case t.kind == kArray && (t.n < 0 || int64(i) < t.n):
			et = t.elem.unqual()
		case i < len(slots):
			et = slots[i].unqual()
		default:
			return out, args
		}
		a := args[0]
		_, braced := a.(*initList)
		if !braced {
			p.complete(baseElem(et))
			inner := false
			switch {
			case et.kind == kArray:
				_, str := a.(*strLit)
				inner = !str || !baseElem(et).isInteger() || et.elem.kind == kArray
			case isAggregate(et):
				inner = len(et.rec.fields) > 0 && p.convRank(a, et) == rkNone
			}
			if inner {
				sub, after := p.elide(et, args)
				if len(after) < len(args) {
					out = append(out, &initList{node: node{tVoid, a.at()}, args: sub})
					args = after
					continue
				}
			}
		}
		out = append(out, a)
		args = args[1:]
	}
	return out, nil
}

// listInit is the expression that initializes the object dst of type t
// with the braced list l.
func (p *parser) listInit(dst expr, t *ctype, l *initList, at pos) expr {
	t = t.unqual()
	p.complete(baseElem(t))
	switch {
	case t.kind == kStruct:
		if et := ilElem(t); et != nil {
			return p.constructAt(dst, t, p.ilArgs(et, l, at), at, mValue)
		}
		ci := classOf(t)
		if len(l.args) == 1 && l.args[0].ty().kind == kStruct && (sameType(l.args[0].ty().unqual(), t) || isBaseOf(t, l.args[0].ty())) {
			return p.constructAt(dst, t, l.args, at, mImplicit)
		}
		if ci != nil && (ci.poly || ci.userCtor && !(ci.noProvided && len(l.args) > 0 && len(ci.bases) == 0)) {
			if s, et := p.listCtor(t, l); s != nil {
				il := s.t.fn.params[1]
				if il.isRef() {
					il = il.elem
				}
				tmp := p.construct(il.unqual(), p.ilArgs(et, l, at), at, true)
				return p.callFunc(s, dst, []expr{tmp}, at)
			}
			return p.constructAt(dst, t, l.args, at, mValue)
		}
		// An aggregate: its members in order, the rest zero.
		list := []stmt{&exprStmt{p.zeroObject(dst, at)}}
		fields := t.rec.fields
		if t.rec.union && len(fields) > 1 {
			fields = fields[:1]
		}
		if l.names == nil {
			args, rest := p.elide(t, l.args)
			if len(rest) > 0 {
				p.errorAt(at, "too many initializers for %s", t)
			}
			l = &initList{node: l.node, args: args}
		} else if len(l.args) > len(fields) {
			p.errorAt(at, "too many initializers for %s", t)
		}
		if l.names != nil {
			fields = t.rec.fields
			for _, name := range l.names {
				found := false
				for _, f := range fields {
					found = found || f.name == name
				}
				if !found {
					p.errorAt(at, "%s has no member %q", t, name)
				}
			}
		}
		for i, f := range fields {
			m := &member{node{f.t, at}, dst, f}
			arg := -1
			if l.names == nil && i < len(l.args) {
				arg = i
			}
			for j, name := range l.names {
				if name == f.name {
					arg = j
				}
			}
			if arg >= 0 {
				list = append(list, &exprStmt{p.initWith(m, l.args[arg], at)})
			} else if l.names != nil && t.rec.union {
				continue
			} else if e := p.defaultMember(m, ci, f, at); e != nil {
				list = append(list, &exprStmt{e})
			}
		}
		return &stmtExpr{node{tVoid, at}, &block{list: list}, nil}
	case t.kind == kArray:
		list := []stmt{&exprStmt{p.zeroObject(dst, at)}}
		if len(l.args) == 1 && t.elem.sizeof() == 1 {
			if s, ok := l.args[0].(*strLit); ok {
				return p.copyBytes(dst, s, at)
			}
		}
		args, rest := p.elide(t, l.args)
		if len(rest) > 0 {
			p.errorAt(at, "too many initializers for %s", t)
		}
		l = &initList{node: l.node, args: args}
		base := p.rvalue(dst)
		for i, a := range l.args {
			elem := &deref{node{t.elem, at}, &binary{node{ptrTo(t.elem), at}, "+", base, p.intc(int64(i), tLong, at)}}
			list = append(list, &exprStmt{p.initWith(elem, a, at)})
		}
		if needsCtor(t.elem) {
			// The elements the list does not give: constructed.
			for i := int64(len(l.args)); i < t.n; i++ {
				elem := &deref{node{t.elem, at}, &binary{node{ptrTo(t.elem), at}, "+", base, p.intc(i, tLong, at)}}
				list = append(list, &exprStmt{p.initWith(elem, &initList{node: node{tVoid, at}}, at)})
			}
		}
		return &stmtExpr{node{tVoid, at}, &block{list: list}, nil}
	case len(l.args) == 0:
		return p.zeroObject(dst, at)
	case len(l.args) == 1:
		return p.initWith(dst, l.args[0], at)
	}
	p.errorAt(at, "too many initializers for a %s", t)
	return nil
}

// defaultMember is the expression that initializes m, the member f of
// an aggregate, when a braced list gives it no initializer: with its
// default member initializer, or its default constructor. It is nil if
// the member is only zeroed.
func (p *parser) defaultMember(m expr, ci *classInfo, f *field, at pos) expr {
	if ci != nil {
		if d, has := ci.nsdmi[f]; has {
			save, saveSc, saveThis := p.pos, p.sc, p.this
			p.pos, p.sc, p.this = d.start, ci.scope, nil
			var e expr
			if p.accept("=") && !p.is("{") {
				e = p.initExpr()
			} else {
				e = p.braceList()
			}
			p.pos, p.sc, p.this = save, saveSc, saveThis
			return p.initWith(m, e, at)
		}
	}
	if needsCtor(f.t) {
		return p.initWith(m, &initList{node: node{tVoid, at}}, at)
	}
	return nil
}

// initWith is the expression that initializes the object dst with a: an
// expression, or a braced list.
func (p *parser) initWith(dst, a expr, at pos) expr {
	t := dst.ty()
	if l, ok := a.(*initList); ok {
		return p.listInit(dst, t, l, at)
	}
	switch {
	case t.kind == kStruct:
		return p.constructAt(dst, t, []expr{a}, at, mImplicit)
	case t.kind == kArray:
		if s, ok := a.(*strLit); ok {
			return p.copyBytes(dst, s, at)
		}
		p.errorAt(at, "an array is initialized with braces")
	}
	return p.initScalar(dst, a, at)
}

// ilArgs are the arguments of std::initializer_list<et>'s constructor
// for the list l: the first of an array of its elements, and their
// number.
func (p *parser) ilArgs(et *ctype, l *initList, at pos) []expr {
	n := int64(len(l.args))
	if n == 0 {
		return []expr{&intConst{node{ptrTo(et.qualified(qConst)), at}, 0}, p.intc(0, tULong, at)}
	}
	at2 := arrayOf(et.unqual(), n)
	arr := p.temporary(at2, at)
	ref := &varRef{node{arr.t, at}, arr}
	var pre []stmt
	for i, a := range l.args {
		elem := &deref{node{et.unqual(), at}, &binary{node{ptrTo(et.unqual()), at}, "+", p.rvalue(ref), p.intc(int64(i), tLong, at)}}
		pre = append(pre, &exprStmt{p.initWith(elem, a, at)})
	}
	first := &seqExpr{node{ptrTo(et.qualified(qConst)), at}, pre, &cast{node{ptrTo(et.qualified(qConst)), at}, p.rvalue(ref)}}
	return []expr{first, p.intc(n, tULong, at)}
}

// fromList is the value of type t that the braced list l makes: a
// class's prvalue, or a scalar.
func (p *parser) fromList(l *initList, t *ctype, at pos) expr {
	t = t.unqual()
	if t.kind == kStruct || t.kind == kArray {
		return &classPR{node{t, at}, func(dst expr) expr { return p.listInit(dst, t, l, at) }}
	}
	switch len(l.args) {
	case 0:
		return p.convertAt(p.intc(0, tInt, at), t, at)
	case 1:
		return p.initConvert(l.args[0], t, at, "initializer")
	}
	p.errorAt(at, "too many initializers for a %s", t)
	return nil
}
