// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package consteval

import (
	"strings"

	"cmd/compile/internal/ir"
	"cmd/compile/internal/noder"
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
	r   ref
	t   *types.Type // the type of r's slots; nil for the nil pointer
	raw *rawMem     // what malloc returned, if nothing gave it a type yet
}

// A rawMem is the memory of a malloc(n). It has slots once it is
// used as a pointer to some type, and then only as that.
type rawMem struct {
	n int64
	s []value
	t *types.Type
}

// typed returns p as a pointer to elements of the type t, making
// malloc's memory of them if it has no type yet. With no t it
// returns p if it has a type.
func (in *interp) typed(n ir.Node, p uptr, t *types.Type) uptr {
	m := p.raw
	if m == nil {
		return p
	}
	if m.s == nil {
		if t == nil {
			in.unsupported(n, "memory of no type")
		}
		types.CalcSize(in.gd, t)
		if t.Size() == 0 {
			in.unsupported(n, "memory of "+t.String())
		}
		count := m.n / t.Size()
		in.step(n, count)
		m.s = make([]value, count)
		for i := range m.s {
			m.s[i] = in.zero(n, t)
		}
		m.t = t
	}
	return uptr{r: ref{s: m.s}, t: m.t}
}

// A leaf is a number or a pointer in memory, off bytes from where a
// walk of the memory started.
type leaf struct {
	s   []value
	i   int
	t   *types.Type
	off int64
}

// leaves returns the numbers and pointers of the size bytes at p.
func (in *interp) leaves(n ir.Node, p uptr, size int64) []leaf {
	if p.t == nil {
		in.panics(n, "nil pointer")
	}
	var out []leaf
	var walk func(s []value, i int, t *types.Type, off int64)
	walk = func(s []value, i int, t *types.Type, off int64) {
		if off >= size {
			return
		}
		in.step(n, 1)
		switch {
		case t.IsArray():
			a := s[i].(*agg)
			for k := range a.e {
				walk(a.e, k, t.Elem(), off+int64(k)*t.Elem().Size())
			}
		case t.IsStruct():
			a := s[i].(*agg)
			for k, f := range t.Fields() {
				walk(a.e, k, f.Type, off+f.Offset)
			}
		case t.IsInteger(), t.IsFloat(), t.IsBoolean(), t.IsPtr():
			if off+t.Size() > size {
				in.unsupported(n, "part of a value")
			}
			out = append(out, leaf{s, i, t, off})
		default:
			in.unsupported(n, "memory of "+t.String())
		}
	}
	types.CalcSize(in.gd, p.t)
	if p.t.Size() == 0 {
		in.unsupported(n, "memory of "+p.t.String())
	}
	for i, off := p.r.i, int64(0); off < size; i, off = i+1, off+p.t.Size() {
		if i >= len(p.r.s) {
			in.panics(n, "out of the object")
		}
		walk(p.r.s, i, p.t, off)
	}
	return out
}

// memcpy copies size bytes from src to dst, which hold the same.
func (in *interp) memcpy(n ir.Node, dstv, srcv value, size int64) {
	dst, ok := dstv.(uptr)
	src, ok2 := srcv.(uptr)
	if !ok || !ok2 || size < 0 {
		in.unsupported(n, "memcpy")
	}
	if size == 0 {
		return
	}
	src = in.typed(n, src, nil)
	dst = in.typed(n, dst, src.t)
	if dst.r.ro {
		in.panics(n, "store in constant data")
	}
	from, to := in.leaves(n, src, size), in.leaves(n, dst, size)
	if len(from) != len(to) {
		in.unsupported(n, "memcpy to another type")
	}
	vals := make([]value, len(from))
	for i, f := range from {
		t := to[i]
		same := f.t.Kind() == t.t.Kind() || f.t.IsInteger() && t.t.IsInteger() && f.t.Size() == t.t.Size() ||
			f.t.IsPtr() && t.t.IsPtr() && types.Identical(f.t, t.t)
		if !same || f.off != t.off || isUptr(f.t) {
			in.unsupported(n, "memcpy to another type")
		}
		vals[i] = f.s[f.i]
		if x, ok := vals[i].(int64); ok {
			vals[i] = norm(t.t, x)
		}
	}
	for i, t := range to {
		t.s[t.i] = vals[i]
	}
}

// memset sets size bytes at dst to c.
func (in *interp) memset(n ir.Node, dstv value, c, size int64) {
	dst, ok := dstv.(uptr)
	if !ok || size < 0 {
		in.unsupported(n, "memset")
	}
	if size == 0 {
		return
	}
	if dst.raw != nil && dst.raw.s == nil {
		if c&0xff == 0 {
			return // it has zeros when it has a type
		}
		in.unsupported(n, "memset of memory of no type")
	}
	dst = in.typed(n, dst, nil)
	if dst.r.ro {
		in.panics(n, "store in constant data")
	}
	b := c & 0xff
	for _, l := range in.leaves(n, dst, size) {
		switch {
		case b == 0:
			l.s[l.i] = in.zero(n, l.t)
		case l.t.IsInteger():
			l.s[l.i] = norm(l.t, b*0x0101010101010101)
		default:
			in.unsupported(n, "memset of "+l.t.String())
		}
	}
}

// allocOf returns T if n is c23.AllocOf[T](size), whose first argument
// is the dictionary of the instance.
func (in *interp) allocOf(n *ir.CallExpr) *types.Type {
	name := ir.StaticCalleeName(n.Fun)
	if s := name.Sym(); !strings.HasPrefix(s.Name, "AllocOf[") || s.Pkg == nil || s.Pkg.Path != "internal/c23" {
		return nil
	}
	if len(n.Args) < 2 || n.Args[0].Op() != ir.OADDR {
		return nil
	}
	dict, ok := n.Args[0].(*ir.AddrExpr).X.(*ir.Name)
	if !ok {
		return nil
	}
	targs := noder.DictTypeArgs(in.gd, dict)
	if len(targs) != 1 || targs[0].HasShape() {
		return nil
	}
	return targs[0]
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
		return uptr{r: v, t: from.Elem()}
	case uptr:
		if isUptr(to) {
			return v
		}
		if v.raw != nil && to.IsPtr() {
			v = in.typed(n, v, to.Elem())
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
	p = in.typed(n, p, nil)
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
	if ok {
		p = in.typed(n, p, nil)
	}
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
	case "Malloc", "AllocRaw", "Calloc":
		size, ok := args[0].(int64)
		if name == "Calloc" {
			m, ok2 := args[1].(int64)
			if !ok2 || m != 0 && uint64(size) > uint64(callSteps)/uint64(m) {
				in.unsupported(n, "calloc")
			}
			size *= m
		}
		if !ok || uint64(size) > callSteps {
			in.unsupported(n, "malloc")
		}
		return uptr{raw: &rawMem{n: size}}, true
	case "Free", "Free1":
		return nil, true
	case "Memcpy1", "Memmove", "Memmove1":
		size, _ := args[2].(int64)
		in.memcpy(n, args[0], args[1], size)
		return args[0], true
	case "Memset", "Memset1":
		c, _ := args[1].(int64)
		size, _ := args[2].(int64)
		in.memset(n, args[0], c, size)
		return args[0], true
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
