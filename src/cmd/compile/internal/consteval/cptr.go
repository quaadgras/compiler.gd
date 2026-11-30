// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package consteval

import (
	"cmd/compile/internal/ir"
	"cmd/compile/internal/types"
)

// What cmd/cc makes of C's pointers. A pointer to a T is a *T, as in
// Go. A string literal is c23.String("..."), the pointer to the first
// byte of constant data. Arithmetic is
//
//	(*T)(unsafe.Add(unsafe.Pointer(p), n))
//
// and a void pointer is a *c23.Void. So an unsafe.Pointer, or a
// *c23.Void, is here a uptr: the pointer that it was made of, with the
// type that it had. It moves by whole elements inside of what it
// points into, or to its end, and becomes a pointer of that type
// again. As a uintptr it is an addr, which can only be compared with,
// and subtracted from, an address in the same object, as C's pointers
// are. Anything else that is done to it ends the evaluation.

type uptr struct {
	r ref
	t *types.Type // the type of r's slots; nil for the nil pointer
}

// An addr is the uintptr that a pointer was converted to.
type addr struct{ p uptr }

// addrCmp compares two addresses in one object, and returns the
// distance between them in bytes.
func (in *interp) addrDiff(n ir.Node, x, y value) int64 {
	a, ok := x.(addr)
	b, ok2 := y.(addr)
	if !ok || !ok2 || a.p.t == nil || b.p.t == nil || !types.Identical(a.p.t, b.p.t) ||
		cap(a.p.r.s) == 0 || len(a.p.r.s) != len(b.p.r.s) || &a.p.r.s[:1][0] != &b.p.r.s[:1][0] {
		in.unsupported(n, "addresses in two objects")
	}
	return int64(a.p.r.i-b.p.r.i) * a.p.t.Size()
}

func isVoidPtr(t *types.Type) bool {
	if !t.IsPtr() {
		return false
	}
	s := t.Elem().Sym()
	return s != nil && s.Name == "Void" && s.Pkg != nil && s.Pkg.Path == "internal/c23"
}

// isUptr reports whether a value of type t is a uptr.
func isUptr(t *types.Type) bool { return t.IsUnsafePtr() || isVoidPtr(t) }

// convPtr converts the pointer v from the type from to the type to,
// one of which is an unsafe.Pointer or a void pointer.
func (in *interp) convPtr(n ir.Node, to, from *types.Type, v value) value {
	switch v := v.(type) {
	case ref:
		if !isUptr(to) || !from.IsPtr() {
			break
		}
		if v.s == nil {
			return uptr{}
		}
		return uptr{v, from.Elem()}
	case uptr:
		if isUptr(to) {
			return v
		}
		if to.Kind() == types.TUINTPTR {
			if v.t == nil {
				return int64(0)
			}
			return addr{v}
		}
		if !to.IsPtr() {
			break
		}
		if v.t == nil {
			return ref{}
		}
		if types.Identical(to.Elem(), v.t) {
			return v.r
		}
		in.unsupported(n, "pointer to "+v.t.String()+" as "+to.String())
	}
	in.unsupported(n, "conversion of a pointer")
	return nil
}

// addPtr is unsafe.Add(p, off).
func (in *interp) addPtr(n ir.Node, p uptr, off int64) value {
	if off == 0 {
		return p
	}
	if p.t == nil {
		in.panics(n, "arithmetic of the nil pointer")
	}
	size := p.t.Size()
	if size == 0 || off%size != 0 {
		in.unsupported(n, "pointer into an element")
	}
	i := int64(p.r.i) + off/size
	if i < 0 || i > int64(len(p.r.s)) {
		in.panics(n, "pointer out of its object")
	}
	p.r.i = int(i)
	return p
}

// cString is c23.String(s): the pointer to the bytes of the literal,
// which end with a 0 and are not to be written.
func (in *interp) cString(n ir.Node, fn *ir.Func, s string) value {
	in.step(n, int64(len(s)))
	e := make([]value, len(s)+1)
	for i := 0; i < len(s); i++ {
		e[i] = norm(fn.Type().Result(0).Type.Elem(), int64(s[i]))
	}
	e[len(s)] = int64(0)
	return ref{s: e, ro: true}
}

// cBytes returns the bytes of the C string at p, without the 0.
func (in *interp) cBytes(n ir.Node, v value) []byte {
	p, ok := v.(uptr)
	if !ok || p.t == nil || p.t.Size() != 1 || !p.t.IsInteger() {
		in.unsupported(n, "string")
	}
	var b []byte
	for i := p.r.i; ; i++ {
		if i >= len(p.r.s) {
			in.panics(n, "string with no end in its object")
		}
		c := byte(p.r.s[i].(int64))
		if c == 0 {
			break
		}
		b = append(b, c)
	}
	in.step(n, int64(len(b)))
	return b
}

// c23Call is the function name of internal/c23, or reports that the
// interpreter has none for it.
func (in *interp) c23Call(n *ir.CallExpr, fn *ir.Func, name string, args []value) (value, bool) {
	switch name {
	case "String":
		if s, ok := args[0].(string); ok {
			return in.cString(n, fn, s), true
		}
	case "Strlen1":
		return int64(len(in.cBytes(n, args[0]))), true
	case "Strcmp1":
		x, y := in.cBytes(n, args[0]), in.cBytes(n, args[1])
		for i := 0; ; i++ {
			var a, b byte
			if i < len(x) {
				a = x[i]
			}
			if i < len(y) {
				b = y[i]
			}
			if a != b || a == 0 {
				return int64(int32(a) - int32(b)), true
			}
		}
	}
	return nil, false
}
