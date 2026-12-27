// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import "reflect"

// An allocator that keeps a block's size before the block has a pointer to
// integers, to the header, which it steps over:
//
//	long long *p = malloc(n + 8);
//	if (p) { p[0] = n; p++; }
//	return (void *)p;
//
// As a pointer to a long long, what malloc returns is an array of them, and
// all of the block is claimed for integers (runtime/cclaim.go): what the
// program then uses the block for would have to take it from that, each
// time, though nothing was ever stored there as a long long. And free(p-1)
// would claim the first word of what is freed.
//
// So a local variable that is used like this is a void * in the Go, which
// claims nothing: it is given what is a void * already, stepped by a
// constant, compared with null, converted to another type of pointer, and
// loaded and stored through, *p, p[1], where it is converted to what it is
// a pointer to, and checked, each time. Its value goes nowhere else as a
// pointer to integers.

// headerVars makes such variables of f void pointers.
func (p *parser) headerVars(f *funcDecl) {
	if p.cxx || target.ilp32() {
		return
	}
	h := &headers{vars: make(map[*symbol]*headerVar)}
	for _, s := range f.locals {
		if s.kind != symVar || s.global || s.addr || !s.stepped || s.isParam || s.cleanup != nil || !s.t.isPtr() || s.t.isRef() || s.t.q&(qAtomic|qVolatile) != 0 {
			continue
		}
		if e := s.t.elem; e.isArith() && e.kind != kComplex && e.sizeof() > 1 && e.q&(qAtomic|qVolatile) == 0 {
			h.vars[s] = &headerVar{t: s.t}
		}
	}
	if len(h.vars) == 0 {
		return
	}
	h.walk(f.body)
	for s, v := range h.vars {
		if v.bad || !v.void || h.nested {
			delete(h.vars, s)
		}
	}
	if len(h.vars) == 0 {
		return
	}
	for s := range h.vars {
		s.t = ptrTo(tVoid)
	}
	h.apply, h.seen = true, nil
	h.walk(f.body)
}

type headerVar struct {
	t    *ctype // the type it was declared with
	bad  bool   // it is used for something else
	void bool   // it is given a void *
}

type headers struct {
	vars   map[*symbol]*headerVar
	seen   map[any]bool
	apply  bool
	nested bool // there is a function in the function
}

// ref is the variable that x is, if it is one of h's.
func (h *headers) ref(x expr) (*varRef, *headerVar) {
	if r, ok := x.(*varRef); ok {
		if v := h.vars[r.sym]; v != nil {
			return r, v
		}
	}
	return nil, nil
}

var (
	headerExpr = reflect.TypeFor[expr]()
	headerStmt = reflect.TypeFor[stmt]()
)

// walk looks at what the node (or statement) n has.
func (h *headers) walk(n any) {
	v := reflect.ValueOf(n)
	if v.Kind() != reflect.Pointer || v.IsNil() || h.seen[n] {
		return
	}
	if h.seen == nil {
		h.seen = make(map[any]bool)
	}
	h.seen[n] = true
	switch n := n.(type) {
	case *nestedFuncStmt:
		h.nested = true
		return
	case *varRef, *label, *ctype, *field:
		return
	case *symbol:
		if n.init == nil {
			return
		}
		if v := h.vars[n]; v != nil {
			if n.init.scalar == nil {
				v.bad = true
				return
			}
			h.value(&n.init.scalar, v)
			return
		}
		if n.init.scalar != nil {
			h.expr(&n.init.scalar)
		}
		for i := range n.init.items {
			if it := &n.init.items[i]; it.x != nil {
				h.expr(&it.x)
			}
		}
		return
	case *exprStmt:
		if h.step(&n.x) {
			return
		}
	case *forStmt:
		if n.post != nil && h.step(&n.post) {
			// (Not again below.)
			post := n.post
			n.post = nil
			h.fields(v.Elem())
			n.post = post
			return
		}
	case *deref:
		if h.place(&n.x) {
			return
		}
	case *unary:
		if n.op == "!" && h.use(&n.x) {
			return
		}
	case *ifStmt:
		if h.use(&n.c) {
			h.walk(n.then)
			h.walk(n.els)
			return
		}
	case *binary:
		if n.op == "==" || n.op == "!=" {
			if isNullConst(n.y) && h.use(&n.x) || isNullConst(n.x) && h.use(&n.y) {
				return
			}
		}
	case *cast:
		if n.t.isPtr() && h.use(&n.x) {
			return
		}
	}
	h.fields(v.Elem())
}

// fields looks at the expressions and statements in v, a struct.
func (h *headers) fields(v reflect.Value) {
	for i := range v.NumField() {
		h.field(v.Field(i))
	}
}

func (h *headers) field(f reflect.Value) {
	switch f.Kind() {
	case reflect.Interface:
		// (The fields are not exported: reflect only reads them, by
		// their addresses.)
		switch f.Type() {
		case headerExpr:
			if s := (*expr)(f.Addr().UnsafePointer()); *s != nil {
				h.expr(s)
			}
		case headerStmt:
			h.walk(*(*stmt)(f.Addr().UnsafePointer()))
		}
	case reflect.Slice:
		for i := range f.Len() {
			h.field(f.Index(i))
		}
	case reflect.Struct:
		h.fields(f)
	case reflect.Pointer:
		if f.IsNil() {
			return
		}
		switch p := f.UnsafePointer(); f.Type() {
		case reflect.TypeFor[*block]():
			h.walk((*block)(p))
		case reflect.TypeFor[*symbol]():
			h.walk((*symbol)(p))
		case reflect.TypeFor[*caseStmt]():
			h.walk((*caseStmt)(p))
		}
	}
}

// expr looks at an expression that is used in some other way than those
// that a header's variable may be.
func (h *headers) expr(x *expr) {
	if _, v := h.ref(*x); v != nil {
		v.bad = true
		return
	}
	h.walk(*x)
}

// use looks at x where a void * may be: a variable, or an assignment to it
// whose value is used.
func (h *headers) use(x *expr) bool {
	if r, v := h.ref(*x); v != nil {
		if h.apply {
			*x = &varRef{node{r.sym.t, r.p}, r.sym}
		}
		return true
	}
	return h.set(x)
}

// set looks at x if it is an assignment to a variable.
func (h *headers) set(x *expr) bool {
	a, ok := (*x).(*assign)
	if !ok || a.op != "=" {
		return false
	}
	r, v := h.ref(a.x)
	if v == nil {
		return false
	}
	h.value(&a.y, v)
	if h.apply {
		*x = &assign{node{r.sym.t, a.p}, "=", &varRef{node{r.sym.t, r.p}, r.sym}, a.y, r.sym.t}
	}
	return true
}

// value looks at x, which v is given.
func (h *headers) value(x *expr, v *headerVar) {
	void := ptrTo(tVoid)
	if c, ok := (*x).(*cast); ok && c.x.ty().isPtr() && c.x.ty().elem.kind == kVoid {
		v.void = true
		h.expr(&c.x)
		if h.apply {
			*x = &cast{node{void, c.p}, c.x}
		}
		return
	}
	if h.sum(x) {
		return
	}
	h.expr(x)
	if h.apply {
		*x = &cast{node{void, (*x).at()}, *x}
	}
}

// sum looks at x if it is a variable, or one and a constant, and makes it
// a void *.
func (h *headers) sum(x *expr) bool {
	if h.use(x) {
		return true
	}
	b, ok := (*x).(*binary)
	if !ok || b.op != "+" && b.op != "-" {
		return false
	}
	r, v := h.ref(b.x)
	k, ok := b.y.(*intConst)
	if v == nil || !ok {
		return false
	}
	if h.apply {
		*x = &binary{node{r.sym.t, b.p}, b.op, &varRef{node{r.sym.t, r.p}, r.sym}, headerSize(k, v)}
	}
	return true
}

// headerSize is k elements of what v is a pointer to, in bytes.
func headerSize(k *intConst, v *headerVar) expr {
	return &intConst{node{tLong, k.p}, k.v * v.t.elem.sizeof()}
}

// place looks at x, which is loaded or stored through.
func (h *headers) place(x *expr) bool {
	t := (*x).ty()
	if !h.sum(x) {
		return false
	}
	if h.apply {
		*x = &cast{node{t, (*x).at()}, *x}
	}
	return true
}

// step looks at x, a whole statement, if it steps a variable or sets it.
func (h *headers) step(x *expr) bool {
	if h.set(x) {
		return true
	}
	var to expr
	var k *intConst
	op := ""
	switch e := (*x).(type) {
	case *incDec:
		to, op, k = e.x, "+=", &intConst{node{tLong, e.p}, 1}
		if e.op == "--" {
			op = "-="
		}
	case *assign:
		if e.op != "+=" && e.op != "-=" {
			return false
		}
		c, ok := e.y.(*intConst)
		if !ok {
			return false
		}
		to, op, k = e.x, e.op, c
	default:
		return false
	}
	r, v := h.ref(to)
	if v == nil {
		return false
	}
	if h.apply {
		*x = &assign{node{r.sym.t, (*x).at()}, op, &varRef{node{r.sym.t, r.p}, r.sym}, headerSize(k, v), r.sym.t}
	}
	return true
}
