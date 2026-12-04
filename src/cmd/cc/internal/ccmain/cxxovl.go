// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"fmt"
	"slices"
	"strings"
)

// C++'s overloaded functions (doc/gd/cxx.md): a name's functions are a
// list through their symbols; a call parses its arguments, then chooses.

// A defArg is a parameter's default argument: its tokens, parsed again
// for each call that uses it, in the scope of the declaration.
type defArg struct {
	start int // the index of its first token; 0 if there is none
	sc    *scope
}

// cxxDeclareFunc declares the function name of type t in C++: a new
// function, or one declared before with the same parameters.
func (p *parser) cxxDeclareFunc(name string, t *ctype, s specs, at pos) *symbol {
	sc := p.sc
	if sc.kind == skBlock {
		sc = p.nsScope()
	}
	qualified := p.declIn != nil
	if qualified {
		sc = p.declIn
	}
	if p.declTo != nil {
		sc, qualified = p.declTo, false
	}
	clink := p.cLinkage(at) && sc.kind == skNamespace || name == "main" && sc.parent == nil
	key := name
	if t.fn.ctor {
		key = "{ctor}"
	}
	head := sc.vars[key]
	if head != nil && head.kind != symFunc {
		if !head.tagName {
			p.errorAt(at, "%q redeclared as a function", name)
		}
		head = nil
	}
	var last *symbol
	for o := head; o != nil; o = o.next {
		last = o
		if o.tmpl != nil {
			continue
		}
		if o.cLink && clink || sameParams(o.t.fn, t.fn) && constThis(o.t.fn) == constThis(t.fn) && o.t.fn.refQ == t.fn.refQ {
			if !sameType(o.t.fn.ret, t.fn.ret) && !(o.cLink && compatible(o.t, t)) {
				p.errorAt(at, "conflicting return types for %q", name)
			}
			// Default arguments accumulate.
			if t.fn.defaults != nil {
				if o.t.fn.defaults == nil {
					o.t.fn.defaults = make([]defArg, len(o.t.fn.params))
				}
				for i, d := range t.fn.defaults {
					if d.start != 0 {
						o.t.fn.defaults[i] = d
					}
				}
			}
			if s.storage == sStatic && sc.kind == skNamespace {
				o.linkage = 'i'
			}
			if s.inline {
				o.comdat = true
			}
			o.always = o.always || s.attrs.always
			if !s.friend {
				o.friendOf = nil
			}
			return o
		}
	}
	if qualified {
		p.errorAt(at, "no declaration matches %s::%s", sc.name, name)
	}
	sym := &symbol{name: name, src: name, kind: symFunc, t: t, global: true, linkage: 'e', p: at, sc: sc, cLink: clink, comdat: s.inline, always: s.attrs.always}
	if !clink {
		sym.name = mangleFunc(sc, name, t.fn, p.tmplSuffix)
	}
	if s.storage == sStatic && sc.kind == skNamespace || inAnon(sc) || unitMangled(sym.name) || strings.Contains(sym.name, "12_GLOBAL__N_1") {
		// (Or an instance of a template with a class of an unnamed
		// namespace for an argument: the unit's own, as the class
		// is, whatever another unit calls by the same name.)
		sym.linkage = 'i'
	}
	if inInstance(sc) {
		sym.comdat = true // a template's: each unit that uses it defines it
	}
	if sc.kind == skTemplate {
		// A function template's instance: not found by name, which
		// finds the template.
	} else {
		sc.addFunc(key, head, last, sym)
	}
	if sc.parent == nil {
		p.u.scope[sym.name] = sym
	}
	p.u.syms = append(p.u.syms, sym)
	return sym
}

// addFunc adds sym to the functions of s that key finds: the list from
// head to last, if there is one. If that is what a using declaration
// before it named, it is another scope's, which it does not join (see
// usingDecl).
func (s *scope) addFunc(key string, head, last, sym *symbol) {
	switch {
	case head == nil:
		s.vars[key] = sym
	case head.sc != s:
		s.usedFuncs = append(s.usedFuncs, head)
		s.vars[key] = sym
	default:
		last.next = sym
	}
}

// refQOK reports whether a member function of the type ft, which may be
// for lvalues or for rvalues only, may be called for obj.
func (p *parser) refQOK(ft *funcType, obj expr) bool {
	switch ft.refQ {
	case 1:
		return ft.recv.elem.q&(qConst|qVolatile) == qConst || p.isLvalueCxx(obj)
	case 2:
		return !p.isLvalueCxx(obj)
	}
	return true
}

func constThis(ft *funcType) bool {
	return ft.recv != nil && ft.recv.elem.q&qConst != 0
}

// unitMangled reports whether a mangled name has in it a class that has
// no name, or is local: the number that it is called by is the unit's
// own, and what another unit calls the same is something else.
func unitMangled(name string) bool {
	for {
		i := strings.Index(name, "._")
		if i < 0 || i+2 >= len(name) {
			return false
		}
		if c := name[i+2]; '0' <= c && c <= '9' {
			return true
		}
		name = name[i+2:] // (an unnamed enumeration's, named by its first constant)
	}
}

// inAnon reports whether sc is within an unnamed namespace.
func inAnon(sc *scope) bool {
	for ; sc != nil; sc = sc.parent {
		if sc.anon {
			return true
		}
	}
	return false
}

// funcSet is the set of functions that sym, a function, is found with.
func funcSet(sym *symbol) []*symbol {
	var set []*symbol
	for o := sym; o != nil; o = o.next {
		set = append(set, o)
	}
	if sym.sc != nil && sym.sc.kind == skNamespace {
		// The functions of an unnamed namespace are found with those of
		// the one it is in.
		in := func(v *symbol) {
			if v == nil || v.kind != symFunc || v == sym {
				return
			}
			for o := v; o != nil; o = o.next {
				if !slices.Contains(set, o) {
					set = append(set, o)
				}
			}
		}
		for _, u := range sym.sc.using {
			if u.anon && u.parent == sym.sc {
				in(u.vars[sym.src])
			}
		}
		if sym.sc.anon && sym.sc.parent != nil {
			in(sym.sc.parent.vars[sym.src])
		}
	}
	if sym.sc != nil {
		own := set
		for _, u := range sym.sc.usedFuncs {
			if u.src == sym.src {
				for o := u; o != nil; o = o.next {
					if !hidden(o, own) {
						set = append(set, o)
					}
				}
			}
		}
	}
	return set
}

// hidden reports whether o, a base's member that a using declaration
// names, is hidden by one of own, which the class declares: one with the
// same parameters.
func hidden(o *symbol, own []*symbol) bool {
	if o.tmpl != nil || o.t.fn.recv == nil {
		return false
	}
	for _, d := range own {
		if d.tmpl != nil || d.t.fn.recv == nil || len(d.t.fn.params) != len(o.t.fn.params) || constThis(d.t.fn) != constThis(o.t.fn) || d.t.fn.refQ != o.t.fn.refQ || d.t.fn.variadic != o.t.fn.variadic {
			continue
		}
		same := true
		for i, pt := range o.t.fn.params {
			same = same && (i == 0 || sameType(pt, d.t.fn.params[i]))
		}
		if same {
			return true
		}
	}
	return false
}

// Ranks of implicit conversions: less is better.
const (
	rkExact    = 0
	rkQual     = 1 // a qualification added
	rkPromo    = 10
	rkConv     = 20
	rkUser     = 30
	rkEllipsis = 40
	rkNone     = -1
)

// qualConv reports whether a pointer to what is a pointer, ve, converts to
// one to pe by more qualifiers further in: int *const * to const int *const *,
// each pointer between being const.
func qualConv(pe, ve *ctype) bool {
	if pe.q&ve.q != ve.q {
		return false
	}
	for pe.isPtr() && ve.isPtr() && !pe.isRef() && !ve.isRef() {
		cst := pe.q&qConst != 0
		pe, ve = pe.elem, ve.elem
		if pe.q&ve.q != ve.q || pe.q != ve.q && !cst {
			return false
		}
		if sameType(pe.unqual(), ve.unqual()) {
			return true
		}
	}
	return false
}

// refConv is the conversion function of the class of a that gives a
// reference that one of type pt binds to: nil if there is none, or if a is
// no class's object.
func (p *parser) refConv(a expr, pt *ctype) *symbol {
	t := a.ty()
	if t.kind != kStruct || pt.ref != 1 || p.userConv > 0 {
		return nil
	}
	var find func(t *ctype, depth int) *symbol
	find = func(t *ctype, depth int) *symbol {
		ci := classOf(t)
		if ci == nil || depth > 8 {
			return nil
		}
		for _, m := range ci.methods {
			if m.tmpl != nil || m.explicit || m.deleted || m.t.fn.conv == nil || m.t.fn.conv.ref != 1 {
				continue
			}
			to := m.t.fn.conv.elem
			if sameType(to.unqual(), pt.elem.unqual()) && pt.elem.q&to.q == to.q && m.t.fn.recv.elem.q&a.ty().q == a.ty().q {
				return m
			}
		}
		for _, b := range ci.bases {
			if m := find(b.t, depth+1); m != nil {
				return m
			}
		}
		return nil
	}
	return find(t, 0)
}

// valueType is the type of e as a value: arrays and functions as
// pointers, without qualifiers.
func valueType(e expr) *ctype {
	t := e.ty()
	switch t.kind {
	case kArray:
		return ptrTo(t.elem)
	case kFunc:
		return ptrTo(t)
	}
	return t.unqual()
}

// convRank ranks the implicit conversion of the argument a to a
// parameter of type pt: rkNone if there is none.
func (p *parser) convRank(a expr, pt *ctype) int {
	if l, ok := a.(*initList); ok {
		return p.listRank(l, pt)
	}
	if !pt.isRef() || pt.elem.q&qConst != 0 {
		to := pt
		if to.isRef() {
			to = to.elem
		}
		if r, ok := p.memPtrRank(a, to); ok {
			return r
		}
	}
	at := a.ty()
	p.completeToRank(at, pt)
	if pt.isRef() {
		to := pt.elem
		if to.kind == kFunc {
			if at.kind == kFunc && sameType(at, to) {
				return rkExact
			}
			if at.isRef() && sameType(at.elem, to) {
				return rkExact // the name of a reference to a function
			}
			if at.isPtr() && sameType(at.elem, to) {
				return rkConv // *f, which is f in the tree
			}
			return rkNone
		}
		lv := p.isLvalueCxx(a) && at.kind != kFunc
		same := sameType(to.unqual(), at.unqual()) || similarArrays(to, at)
		base := !same && isBaseOf(to, at)
		if same || base {
			r := rkExact
			if base {
				r = rkConv
			}
			if lv {
				if pt.ref == 2 {
					return rkNone
				}
				if to.q&at.q != at.q {
					return rkNone
				}
				if to.q != at.q && r == rkExact {
					r = rkQual
				}
				return r
			}
			// An rvalue: T && before const T &.
			if pt.ref == 2 {
				return r
			}
			if to.q&qConst == 0 {
				return rkNone
			}
			if r == rkExact {
				r = rkQual
			} else {
				r++
			}
			return r
		}
		if p.refConv(a, pt) != nil {
			return rkUser
		}
		if pt.ref == 1 && to.q&qConst == 0 {
			return rkNone
		}
		// A temporary of the referred type: an rvalue, which T && binds
		// better than const T &.
		r := p.convRank(a, to.unqual())
		if r != rkNone && pt.ref == 1 {
			r++
		}
		return r
	}
	vt := valueType(a)
	pt = pt.unqual()
	if pt.kind == kStruct || vt.kind == kStruct {
		return p.classConvRank(a, vt, pt)
	}
	if sameType(vt, pt) {
		return rkExact
	}
	switch {
	case pt.isPtr() && vt.isPtr():
		if sameType(pt.elem.unqual(), vt.elem.unqual()) {
			if pt.elem.q&vt.elem.q != vt.elem.q {
				return rkNone
			}
			return rkQual
		}
		if pt.elem.kind == kVoid && vt.elem.kind != kFunc && pt.elem.q&vt.elem.q == vt.elem.q {
			if pt.elem.q != vt.elem.q {
				return rkConv + 3
			}
			return rkConv + 2 // after a conversion to a base
		}
		if isBaseOf(pt.elem, vt.elem) && pt.elem.q&vt.elem.q == vt.elem.q {
			if pt.elem.q != vt.elem.q {
				return rkConv + 1 // after the base with the same qualifiers
			}
			return rkConv
		}
		if qualConv(pt.elem, vt.elem) {
			return rkQual
		}
		if pt.elem.chr == vt.elem.chr && compatible(pt.elem.unqual(), vt.elem.unqual()) {
			return rkQual // C's compatible types (an array of unknown length)
		}
		// A pointer to arrays, to one of arrays whose elements are
		// more qualified: int (*)[3] to const int (*)[3].
		pe, ve := pt.elem, vt.elem
		pq, vq := pe.q, ve.q
		for pe.kind == kArray && ve.kind == kArray && pe.n == ve.n {
			pe, ve = pe.elem, ve.elem
			pq, vq = pq|pe.q, vq|ve.q
		}
		if pe != pt.elem && sameType(pe.unqual(), ve.unqual()) && pq&vq == vq {
			return rkQual
		}
		return rkNone
	case pt.isPtr():
		if vt.kind == kNullptr || isNullConst(a) {
			return rkConv
		}
		return rkNone
	case pt.kind == kNullptr:
		if isNullConst(a) {
			return rkConv
		}
		return rkNone
	case pt.kind == kBool:
		if vt.isArith() || vt.isPtr() || vt.kind == kNullptr {
			if vt.enum != nil && vt.enum.scoped {
				return rkNone
			}
			if vt.isPtr() || vt.kind == kNullptr {
				return rkConv + 3 // a pointer to bool: after its other conversions
			}
			return rkConv
		}
		return rkNone
	case pt.isArith() && vt.isArith():
		if vt.enum != nil && vt.enum.scoped || pt.enum != nil {
			return rkNone // no conversion from a scoped enumeration, or to an enumeration
		}
		if vt.isInteger() && pt.isInteger() && sameType(promote(vt), pt) && (vt.rank() < 320 || vt.enum != nil || vt.chr != 0) {
			return rkPromo
		}
		if vt.kind == kFloat && pt.kind == kDouble {
			return rkPromo
		}
		return rkConv
	}
	return rkNone
}

// An adlRef is an unqualified function name that is called: set are
// the functions ordinary lookup finds.
type adlRef struct {
	node
	name  string
	set   []*symbol
	targs []targ // explicit template arguments
	noADL bool   // the name is qualified
}

// A candidate is a function a call may be to, with the rank of each
// argument's conversion (the object's first).
type candidate struct {
	sym   *symbol
	ranks []int     // of the conversions: rk..., and above it baseDistance
	tmpl  bool      // a function template's instance
	from  *template // tmpl: the template
}

// viable ranks a call of sym with the arguments args, on the object obj
// if sym is a member function.
func (p *parser) viable(sym *symbol, obj expr, args []expr) (candidate, bool) {
	if sym.tmpl != nil {
		// A function template: its instance for these arguments.
		inst := p.instantiateFor(sym, args, sym.p)
		if inst == nil {
			return candidate{}, false
		}
		c, ok := p.viable(inst, obj, args)
		c.tmpl, c.from = true, sym.tmpl
		return c, ok
	}
	ft := sym.t.fn
	c := candidate{sym: sym}
	params := ft.params
	objRank := rkExact
	if ft.recv != nil {
		params = params[1:]
		if obj != nil {
			oq, rq := obj.ty().q, ft.recv.elem.q
			if rq&oq != oq {
				return c, false
			}
			if rq != oq {
				objRank = rkQual
			}
			if !p.refQOK(ft, obj) {
				return c, false
			}
		}
	}
	c.ranks = append(c.ranks, objRank)
	if len(args) > len(params) && !ft.variadic {
		return c, false
	}
	for i := len(args); i < len(params); i++ {
		k := i + len(ft.params) - len(params)
		if k >= len(ft.defaults) || ft.defaults[k].start == 0 {
			return c, false
		}
	}
	for i, a := range args {
		if i >= len(params) {
			c.ranks = append(c.ranks, rkEllipsis)
			continue
		}
		r := p.convRank(a, params[i])
		if r == rkNone {
			return c, false
		}
		if r == rkConv || r == rkConv+1 {
			r |= min(baseDistance(a.ty(), params[i]), 255) << 8
		}
		c.ranks = append(c.ranks, r)
	}
	return c, true
}

// better reports whether a is a better candidate than b.
func better(a, b candidate) bool {
	strictly := false
	for i := range a.ranks {
		x, y := a.ranks[i], b.ranks[i]
		if x, y := x&0xFF, y&0xFF; x != y {
			if x > y {
				return false
			}
			strictly = true
			continue
		}
		if x > y {
			return false // to a base that is further away
		}
		if x < y {
			strictly = true
		}
	}
	return strictly
}

// baseDistance is how many classes a conversion of from, or of what it
// points to, to the base to, or to a pointer or reference to it, goes
// through: 0 if it is no such conversion.
func baseDistance(from, to *ctype) int {
	if to.isRef() {
		to = to.elem
	}
	if to.kind == kPtr {
		to = to.elem
		if from.kind == kPtr {
			from = from.elem
		}
	}
	if from.kind != kStruct || to.kind != kStruct {
		return 0
	}
	var up func(t *ctype) int
	up = func(t *ctype) int {
		if t.rec == to.rec {
			return 1
		}
		n := 0
		if c := classOf(t); c != nil {
			for _, b := range c.bases {
				if d := up(b.t); d != 0 && (n == 0 || d < n-1) {
					n = d + 1
				}
			}
		}
		return n
	}
	return max(up(from)-1, 0)
}

// resolve chooses the function of set that a call with args (on obj, for
// member functions) is to: nil, with no error, if none is viable and
// quiet.
func (p *parser) resolve(set []*symbol, obj expr, args []expr, at pos, name string, quiet bool) *symbol {
	var cands []candidate
	for _, s := range set {
		if s.tmpl == nil && len(p.explicitT) > 0 {
			continue // f<T>(x) names a template
		}
		if c, ok := p.viable(s, obj, args); ok {
			cands = append(cands, c)
		}
	}
	if len(cands) == 0 {
		if quiet {
			return nil
		}
		var ts []string
		for _, a := range args {
			ts = append(ts, a.ty().String())
		}
		var decls []string
		for _, s := range set {
			decls = append(decls, fmt.Sprintf("\n\t%s:%d: %s", s.p.file, s.p.line, s.t))
		}
		p.errorAt(at, "no matching function for call to %s(%s)%s", name, strings.Join(ts, ", "), strings.Join(decls, ""))
	}
	if debugSFINAE && len(cands) > 1 {
		for _, c := range cands {
			println("candidate", c.sym.name, fmt.Sprint(c.ranks))
		}
	}
	best := cands[0]
	for _, c := range cands[1:] {
		if better(c, best) || !better(best, c) && best.tmpl && (!c.tmpl || p.moreSpecialized(c.from, best.from)) {
			best = c
		}
	}
	for _, c := range cands {
		if c.sym != best.sym && !better(best, c) {
			if c.tmpl {
				continue // a function that is not a template's is better; of two templates, the first
			}
			if quiet {
				return nil
			}
			p.errorAt(at, "call of overloaded %s is ambiguous:\n\t%s:%d: %s\n\t%s:%d: %s", name,
				best.sym.p.file, best.sym.p.line, best.sym.t, c.sym.p.file, c.sym.p.line, c.sym.t)
		}
	}
	return best.sym
}

// moreSpecialized reports whether the function template a is more
// specialized than b: b's parameters can be deduced from a's, and a's
// cannot be from b's.
func (p *parser) moreSpecialized(a, b *template) bool {
	if a == nil || b == nil || a == b {
		return false
	}
	pa, pb := p.funcPattern(a), p.funcPattern(b)
	if pa == nil || pb == nil {
		return false
	}
	// from reports whether y's parameters are deduced from x's.
	from := func(x *funcType, y *funcType, ty *template) bool {
		xs, ys := x.params, y.params
		if x.recv != nil {
			xs = xs[1:]
		}
		if y.recv != nil {
			ys = ys[1:]
		}
		if len(xs) != len(ys) {
			return false
		}
		bound, set := make([]targ, len(ty.params)), make([]bool, len(ty.params))
		for i := range xs {
			xt, yt := xs[i], ys[i]
			if xt.isRef() {
				xt = xt.elem
			}
			if yt.isRef() {
				yt = yt.elem
			}
			if !p.unify(yt.unqual(), xt.unqual(), bound, set) {
				return false
			}
		}
		return true
	}
	return from(pa, pb, b) && !from(pb, pa, a)
}

// callArgs parses a call's arguments, after its "(", unconverted.
func (p *parser) callArgs() []expr { return p.exprList(")") }

// defaultArg parses parameter i's default argument again.
func (p *parser) defaultArg(ft *funcType, i int) expr {
	d := ft.defaults[i]
	save, saveSc, saveThis := p.pos, p.sc, p.this
	p.pos, p.sc, p.this = d.start, d.sc, nil
	e := p.assignment()
	p.pos, p.sc, p.this = save, saveSc, saveThis
	return e
}

// passArg is the argument a as passed to a parameter of type pt.
func (p *parser) passArg(a expr, pt *ctype, at pos) expr {
	if pt.kind == kStruct {
		return p.classArg(a, pt, at)
	}
	return p.initConvert(a, pt, a.at(), "argument")
}

// callFunc is the call of the function sym with args: on the object obj,
// if sym is a non-static member function.
func (p *parser) callFunc(sym *symbol, obj expr, args []expr, at pos) expr {
	if (hasAuto(sym.t.fn.ret) || sym.constFn && sym.t.fn.recv == nil) && sym.late != nil && !sym.defined {
		// (A constexpr function's call may be a constant: consteval.go.)
		// Its return type is its body's: parsed now.
		lf := sym.late
		sym.late = nil
		p.replay(lf.start, sym.sc, func() {
			if sym.lateSc != nil {
				p.sc = sym.lateSc
			}
			p.inLambda(sym)
			p.defineFunc(sym, lf.ft, lf.name, lf.at, true)
		})
	}
	ft := sym.t.fn
	var out []expr
	params := ft.params
	if ft.recv != nil {
		if obj == nil {
			p.errorAt(at, "call of the member function %s without an object", sym.src)
		}
		out = append(out, &cast{node{ft.recv, at}, p.baseAddr(p.addressOf(obj, at), ft.recv.elem, at)})
		params = params[1:]
	}
	for i, pt := range params {
		if i < len(args) {
			out = append(out, p.passArg(args[i], pt, at))
		} else {
			out = append(out, p.passArg(p.defaultArg(ft, i+len(ft.params)-len(params)), pt, at))
		}
	}
	for _, a := range args[min(len(args), len(params)):] {
		v := p.rvalue(a)
		out = append(out, p.convert(v, promoteArg(v.ty())))
	}
	sym.used = sym.used || p.unevaluated == 0
	p.use(sym)
	direct := p.direct
	p.direct = false
	if sym.virtual && !ft.dtor && ft.recv != nil && !direct && !p.exactObject(obj) {
		// A virtual call: of the function in the object's table.
		if slot, ok := classOf(ft.recv.elem).vslot[sym]; ok {
			var pre []stmt
			if !noEffects(out[0]) {
				tmp := p.newLocalOrStatic("this", out[0].ty().unqual(), at)
				tv := &varRef{node{tmp.t, at}, tmp}
				pre = []stmt{&exprStmt{&assign{node{tmp.t, at}, "=", tv, out[0], tmp.t}}}
				out[0] = tv
			}
			fn := p.virtualFn(out[0], slot, sym.t, at)
			return p.wrapPre(pre, p.callResult(&call{node{ft.ret.unqual(), at}, fn, ft, out}, ft, at))
		}
	}
	fn := &decay{node{ptrTo(sym.t), at}, &varRef{node{sym.t, at}, sym}}
	c := &call{node{ft.ret.unqual(), at}, fn, ft, out}
	if sym.constFn && !ft.ret.isRef() && constFnBody(c) != nil {
		// A constexpr function's call with constants is the constant,
		// where it is written: an operand of the length of an array or
		// of a bit-field's width folds with it, as the call alone does
		// (foldInt).
		if v, ok := p.foldConstCall(c); ok {
			return &intConst{node{c.t, at}, v}
		}
	}
	return p.callResult(c, ft, at)
}

// callResult is a call's value to C++: what a returned reference refers
// to, or a class's object.
func (p *parser) callResult(c *call, ft *funcType, at pos) expr {
	p.complete(ft.ret)
	if ft.ret.kind == kStruct && !ft.ret.rec.complete {
		p.errorAt(at, "calling a function returning an incomplete type")
	}
	if ft.ret.isRef() {
		c.t = ft.ret
		e := p.unref(c)
		if ft.ret.ref == 2 {
			p.xvalue(e)
		}
		return e
	}
	if ft.ret.kind == kStruct {
		return p.classResult(c, at)
	}
	return p.fenvMark(c)
}

// cxxCall types a call of x in C++, after its "(".
func (p *parser) cxxCall(x expr, at pos) expr {
	return p.simdMem(p.cxxCallArgs(x, p.callArgs(), at))
}

// cxxCallArgs is the call of x with the arguments args.
func (p *parser) cxxCallArgs(x expr, args []expr, at pos) expr {
	switch x := x.(type) {
	case *adlRef:
		set := x.set
		seen := map[*symbol]bool{}
		for _, s := range set {
			seen[s] = true
		}
		for _, a := range args {
			if x.noADL {
				break
			}
			for _, sc := range argScopes(a.ty()) {
				if s := sc.find(x.name); s != nil && s.kind == symFunc {
					for _, o := range funcSet(s) {
						if !seen[o] {
							seen[o] = true
							set = append(set, o)
						}
					}
				}
			}
		}
		if len(set) == 0 {
			p.errorAt(at, "%q undeclared", x.name)
		}
		p.explicitT = x.targs
		sym := p.resolve(set, p.thisOrNil(set, at), args, at, x.name, false)
		p.explicitT = nil
		if sym.t.fn.recv != nil {
			return p.callFunc(sym, p.thisObject(at), args, at)
		}
		return p.callFunc(sym, nil, args, at)
	case *varRef:
		if x.sym.kind == symFunc {
			set := funcSet(x.sym)
			sym := p.resolve(set, p.thisOrNil(set, at), args, at, x.sym.src, false)
			if sym.t.fn.recv != nil {
				// A member function named within its class: on *this.
				p.direct = p.qualified[x]
				return p.callFunc(sym, p.thisObject(at), args, at)
			}
			return p.callFunc(sym, nil, args, at)
		}
	case *pmfCall:
		return p.callPMF(x, args, at)
	case *methodRef:
		p.explicitT = x.targs
		sym := p.resolve(x.set, x.obj, args, at, x.set[0].src, false)
		p.explicitT = nil
		if sym.t.fn.recv == nil {
			return p.callFunc(sym, nil, args, at)
		}
		p.direct = x.direct
		return p.callFunc(sym, x.obj, args, at)
	}
	if x.ty().kind == kStruct {
		// An object with operator().
		if e := p.memberCall(x, "operator()", args, at); e != nil {
			return e
		}
		p.errorAt(at, "no match for call to an object of type %s", x.ty())
	}
	fx := p.rvalue(x)
	t := fx.ty()
	if !t.isPtr() || t.elem.kind != kFunc {
		p.errorAt(at, "called object is not a function or function pointer")
	}
	ft := t.elem.fn
	if len(args) < len(ft.params) || len(args) > len(ft.params) && !ft.variadic {
		p.errorAt(at, "wrong number of arguments to function")
	}
	var out []expr
	for i, a := range args {
		if i < len(ft.params) {
			out = append(out, p.passArg(a, ft.params[i], at))
		} else {
			v := p.rvalue(a)
			out = append(out, p.convert(v, promoteArg(v.ty())))
		}
	}
	return p.callResult(&call{node{ft.ret.unqual(), at}, fx, ft, out}, ft, at)
}

// hasTemplate reports whether a set of functions has a function
// template.
func hasTemplate(set []*symbol) bool {
	for _, s := range set {
		if s.tmpl != nil {
			return true
		}
	}
	return false
}

// thisOrNil is *this, if the functions of set may be member functions
// called on it.
func (p *parser) thisOrNil(set []*symbol, at pos) expr {
	if p.this == nil || p.lambda != nil && p.lambda.classThis == nil {
		return nil
	}
	for _, s := range set {
		if s.sc != nil {
			sc := s.sc
			for sc.kind == skTemplate && sc.parent != nil {
				sc = sc.parent
			}
			if sc.kind != skClass {
				continue
			}
			if p.lambda != nil && (s.tmpl == nil && s.t.fn.recv == nil || s.tmpl != nil && s.tmpl.static) {
				// A static member function: a lambda that calls
				// only such does not capture this (and so may be a
				// pointer to a function).
				continue
			}
			return p.thisObject(at)
		}
	}
	return nil
}

// completeToRank defines the classes that ranking the conversion of
// an argument of type at to a parameter of type pt looks into, if they
// are templates' instances: a class that is converted (its constructors
// and conversion functions), and the classes two different pointers
// point to (one may be the other's base). Nothing else is: a pointer to
// a class converts to void * or to itself whatever the class is, which
// need not be complete.
func (p *parser) completeToRank(at, pt *ctype) {
	byRef := pt.isRef()
	if byRef {
		pt = pt.elem
	}
	if at.kind == kStruct || pt.kind == kStruct {
		if at.kind == kStruct && pt.kind == kStruct && at.rec == pt.rec && byRef {
			return
		}
		p.complete(at)
		p.complete(pt)
		return
	}
	pointee := func(t *ctype) *ctype {
		if (t.kind == kPtr || t.kind == kArray) && t.elem != nil && t.elem.kind == kStruct {
			return t.elem
		}
		return nil
	}
	if ac, pc := pointee(at), pointee(pt); ac != nil && pc != nil && ac.rec != pc.rec {
		p.complete(ac)
		p.complete(pc)
	}
}
