// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package consteval

import (
	"go/constant"
	"math"
	"math/bits"
	"unicode/utf8"

	"cmd/compile/internal/base"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/types"
)

// A value is what an expression of the interpreted program evaluates to:
//
//	int64       every integer type, extended from the type's width
//	            by its sign (so a uint64 is its bits)
//	float64     float32 (rounded) and float64
//	bool, string
//	*agg        an array or a struct
//	slice       a slice
//	ref         a pointer
//	uptr        an unsafe.Pointer (see cptr.go)
//	iface       an interface (see reflect.go)
//	null        the nil map, channel or function: the only one there is
//	rvalue      a reflect.Value
//	tuple       the results of a call that has several
//
// An *agg belongs to the one slot that holds it: reading an array or
// a struct copies it, and storing one copies into the slot's own, so
// that pointers into a variable stay good when it is assigned.
type value any

type agg struct{ e []value }

// A slice of the program is a slice of slots: its length, capacity,
// nilness and sharing are those of e.
type slice struct{ e []value }

// A ref points to the slot s[i]. The nil pointer has no s. A pointer
// that C moved may be at the end of s, where there is no slot. ro is
// set for a pointer into constant data, which is not to be written.
type ref struct {
	s  []value
	i  int
	ro bool
}

type tuple []value

type null struct{}

// An abort ends an evaluation: the call is then left for run time.
type abort struct {
	n   ir.Node
	why string
	// poison is set when the function is not worth another try with
	// other arguments: it does what the interpreter does not.
	poison bool
}

type ctl int

const (
	cNext ctl = iota
	cBreak
	cContinue
	cReturn
	cFall
)

type frame struct {
	vars    map[*ir.Name][]value
	results []*ir.Name
	// inits has, for the expression that is evaluated, the variables
	// that hold what their declarations gave them.
	inits map[*ir.Name]ir.Node
	// zeroed has those that assignments fill, before the expression.
	zeroed map[*ir.Name]bool
}

type interp struct {
	gd    *base.Invocation
	st    *state
	steps int64
	depth int
	label *types.Sym // of the break or continue under way
}

const maxDepth = 2000

// unsupported ends the evaluation for something that the interpreter
// does not do, or that has an effect outside of the call.
func (in *interp) unsupported(n ir.Node, why string) {
	panic(&abort{n, why, true})
}

// panics ends the evaluation because the program panics there (or
// may): it must do so at run time.
func (in *interp) panics(n ir.Node, why string) {
	panic(&abort{n, why, false})
}

func (in *interp) step(n ir.Node, cost int64) {
	in.steps -= cost
	if in.steps < 0 {
		panic(&abort{n, "out of budget", true})
	}
}

func norm(t *types.Type, x int64) int64 {
	size := t.Size()
	if size >= 8 {
		return x
	}
	shift := uint(64 - 8*size)
	if t.IsSigned() {
		return x << shift >> shift
	}
	return int64(uint64(x) << shift >> shift)
}

func roundFloat(t *types.Type, x float64) float64 {
	if t.Kind() == types.TFLOAT32 {
		return float64(float32(x))
	}
	return x
}

func (in *interp) zero(n ir.Node, t *types.Type) value {
	switch {
	case t.IsInterface():
		return iface{}
	case isReflect(t, "Value"):
		return rvalue{}
	case t.IsMap(), t.IsChan(), t.Kind() == types.TFUNC:
		return null{}
	case t.IsInteger():
		return int64(0)
	case t.IsFloat():
		return float64(0)
	case t.IsBoolean():
		return false
	case t.IsString():
		return ""
	case isUptr(t):
		return uptr{}
	case t.IsPtr():
		return ref{}
	case t.IsSlice():
		return slice{}
	case t.IsArray():
		in.step(n, t.NumElem())
		a := &agg{make([]value, t.NumElem())}
		for i := range a.e {
			a.e[i] = in.zero(n, t.Elem())
		}
		return a
	case t.IsStruct():
		fields := t.Fields()
		a := &agg{make([]value, len(fields))}
		for i, f := range fields {
			a.e[i] = in.zero(n, f.Type)
		}
		return a
	}
	in.unsupported(n, "type "+t.String())
	return nil
}

func (in *interp) copyVal(n ir.Node, v value) value {
	if a, ok := v.(*agg); ok {
		in.step(n, int64(len(a.e)))
		c := &agg{make([]value, len(a.e))}
		for i, e := range a.e {
			c.e[i] = in.copyVal(n, e)
		}
		return c
	}
	return v
}

// assign stores v, which nothing else holds, in dst[i].
func assign(dst []value, i int, v value) {
	if a, ok := v.(*agg); ok {
		if d, ok := dst[i].(*agg); ok && d != a {
			for j := range a.e {
				assign(d.e, j, a.e[j])
			}
			return
		}
	}
	dst[i] = v
}

func (in *interp) equal(n ir.Node, x, y value) bool {
	switch x := x.(type) {
	case int64:
		return x == y.(int64)
	case float64:
		return x == y.(float64)
	case bool:
		return x == y.(bool)
	case string:
		y := y.(string)
		in.step(n, int64(min(len(x), len(y))/16))
		return x == y
	case *agg:
		y := y.(*agg)
		for i := range x.e {
			if !in.equal(n, x.e[i], y.e[i]) {
				return false
			}
		}
		return true
	case ref:
		y := y.(ref)
		if x.s == nil || y.s == nil {
			return x.s == nil && y.s == nil
		}
		return &x.s[x.i] == &y.s[y.i]
	case slice:
		y := y.(slice)
		if x.e != nil && y.e != nil {
			in.unsupported(n, "comparison of slices")
		}
		return x.e == nil && y.e == nil
	case uptr:
		y := y.(uptr)
		return in.equal(n, x.r, y.r)
	case addr:
		if y, ok := y.(addr); ok {
			return in.equal(n, x.p.r, y.p.r)
		}
	case null:
		return true // compared with nil
	case iface:
		y := y.(iface)
		if x.t == nil || y.t == nil {
			return x.t == nil && y.t == nil
		}
		if xt, ok := x.v.(rtype); ok {
			yt, ok := y.v.(rtype)
			return ok && types.Identical(xt.t, yt.t)
		}
		if x.t.IsInterface() || y.t.IsInterface() {
			return false
		}
		if !types.Identical(x.t, y.t) {
			return false
		}
		if !types.IsComparable(x.t) {
			in.panics(n, "comparing uncomparable type")
		}
		return in.equal(n, x.v, y.v)
	}
	in.unsupported(n, "comparison")
	return false
}

func (in *interp) fieldIndex(n ir.Node, t *types.Type, f *types.Field) int {
	for i, tf := range t.Fields() {
		if tf == f {
			return i
		}
	}
	for i, tf := range t.Fields() {
		if tf.Sym == f.Sym && tf.Offset == f.Offset {
			return i
		}
	}
	in.unsupported(n, "field")
	return 0
}

func (in *interp) index(f *frame, n ir.Node, length int) int {
	i := in.eval(f, n).(int64)
	if uint64(i) >= uint64(length) {
		in.panics(n, "index out of range")
	}
	return int(i)
}

func (in *interp) slot(f *frame, n *ir.Name) []value {
	if s, ok := f.vars[n]; ok {
		return s
	}
	if e, ok := f.inits[n]; ok {
		s := []value{in.eval(f, e)}
		f.vars[n] = s
		return s
	}
	switch n.Class {
	case ir.PAUTO, ir.PPARAMOUT:
		if f.vars == nil || f.inits != nil && !f.zeroed[n] || n.IsClosureVar() {
			break
		}
		s := []value{in.zero(n, n.Type())}
		f.vars[n] = s
		return s
	case ir.PEXTERN:
		in.unsupported(n, "global variable")
	}
	in.unsupported(n, "variable")
	return nil
}

// addr returns the slot that the addressable expression n denotes.
func (in *interp) addr(f *frame, n ir.Node) ref {
	in.step(n, 1)
	switch n.Op() {
	case ir.ONAME:
		return ref{s: in.slot(f, n.(*ir.Name))}
	case ir.OPAREN:
		return in.addr(f, n.(*ir.ParenExpr).X)
	case ir.OINDEX:
		n := n.(*ir.IndexExpr)
		switch t := n.X.Type(); {
		case t.IsSlice():
			e := in.eval(f, n.X).(slice).e
			return ref{s: e, i: in.index(f, n.Index, len(e))}
		case t.IsArray():
			r := in.addr(f, n.X)
			e := r.s[r.i].(*agg).e
			return ref{s: e, i: in.index(f, n.Index, len(e)), ro: r.ro}
		}
	case ir.ODOT:
		n := n.(*ir.SelectorExpr)
		r := in.addr(f, n.X)
		return ref{s: r.s[r.i].(*agg).e, i: in.fieldIndex(n, n.X.Type(), n.Selection), ro: r.ro}
	case ir.ODOTPTR:
		n := n.(*ir.SelectorExpr)
		r := in.deref(f, n.X)
		return ref{r.s[r.i].(*agg).e, in.fieldIndex(n, n.X.Type().Elem(), n.Selection), r.ro}
	case ir.ODEREF:
		return in.deref(f, n.(*ir.StarExpr).X)
	}
	in.unsupported(n, "address of "+n.Op().String())
	return ref{}
}

func (in *interp) deref(f *frame, n ir.Node) ref {
	if !n.Type().IsPtr() {
		in.unsupported(n, "pointer")
	}
	if isUptr(n.Type()) {
		in.unsupported(n, "void pointer")
	}
	r := in.eval(f, n).(ref)
	if r.s == nil {
		in.panics(n, "nil pointer dereference")
	}
	if r.i >= len(r.s) {
		in.panics(n, "pointer at the end of its object")
	}
	return r
}

func (in *interp) literal(n ir.Node) value {
	t := n.Type()
	v := n.Val()
	switch v.Kind() {
	case constant.Bool:
		return constant.BoolVal(v)
	case constant.String:
		return constant.StringVal(v)
	case constant.Int:
		if t.IsFloat() {
			x, _ := constant.Float64Val(v)
			return roundFloat(t, x)
		}
		if x, ok := constant.Int64Val(v); ok {
			if t.IsInteger() {
				return norm(t, x)
			}
			if t.IsUntyped() {
				return x
			}
		} else if x, ok := constant.Uint64Val(v); ok && t.IsInteger() {
			return norm(t, int64(x))
		}
	case constant.Float:
		if t.IsFloat() {
			x, _ := constant.Float64Val(v)
			return roundFloat(t, x)
		}
	}
	in.unsupported(n, "constant")
	return nil
}

func (in *interp) eval(f *frame, n ir.Node) value {
	in.step(n, 1)
	if init := n.Init(); len(init) != 0 {
		if in.execList(f, init) != cNext {
			in.unsupported(n, "init")
		}
	}
	switch n.Op() {
	case ir.OLITERAL:
		return in.literal(n)

	case ir.ONIL:
		switch t := n.Type(); {
		case isUptr(t):
			return uptr{}
		case t.IsPtr():
			return ref{}
		case t.IsSlice():
			return slice{}
		case t.IsInterface():
			return iface{}
		case t.IsMap(), t.IsChan(), t.Kind() == types.TFUNC:
			return null{}
		}

	case ir.ONAME:
		n := n.(*ir.Name)
		if n.Class == ir.PFUNC {
			break
		}
		return in.copyVal(n, in.slot(f, n)[0])

	case ir.OPAREN:
		return in.eval(f, n.(*ir.ParenExpr).X)

	case ir.OADD, ir.OSUB, ir.OMUL, ir.ODIV, ir.OMOD, ir.OAND, ir.OOR, ir.OXOR, ir.OANDNOT, ir.OLSH, ir.ORSH:
		n := n.(*ir.BinaryExpr)
		x := in.eval(f, n.X)
		y := in.eval(f, n.Y)
		return in.binary(n, n.Op(), n.Type(), x, y, n.Y.Type())

	case ir.OADDSTR:
		n := n.(*ir.AddStringExpr)
		s := ""
		for _, e := range n.List {
			s += in.eval(f, e).(string)
			in.step(n, int64(len(s)/8))
		}
		return s

	case ir.OEQ, ir.ONE, ir.OLT, ir.OLE, ir.OGT, ir.OGE:
		n := n.(*ir.BinaryExpr)
		t := n.X.Type()
		if t.IsInterface() != n.Y.Type().IsInterface() {
			break
		}
		x := in.eval(f, n.X)
		y := in.eval(f, n.Y)
		switch n.Op() {
		case ir.OEQ:
			return in.equal(n, x, y)
		case ir.ONE:
			return !in.equal(n, x, y)
		}
		c := 0
		unordered := false
		switch x := x.(type) {
		case int64:
			y := y.(int64)
			if t.IsInteger() && !t.IsSigned() {
				c = cmp(uint64(x), uint64(y))
			} else {
				c = cmp(x, y)
			}
		case float64:
			y := y.(float64)
			unordered = x != x || y != y
			c = cmp(x, y)
		case string:
			y := y.(string)
			in.step(n, int64(min(len(x), len(y))/16))
			c = cmp(x, y)
		case addr:
			c = cmp(in.addrDiff(n, x, y), 0)
		default:
			in.unsupported(n, "comparison")
		}
		if unordered {
			return false
		}
		switch n.Op() {
		case ir.OLT:
			return c < 0
		case ir.OLE:
			return c <= 0
		case ir.OGT:
			return c > 0
		}
		return c >= 0

	case ir.OANDAND:
		n := n.(*ir.LogicalExpr)
		return in.eval(f, n.X).(bool) && in.eval(f, n.Y).(bool)
	case ir.OOROR:
		n := n.(*ir.LogicalExpr)
		return in.eval(f, n.X).(bool) || in.eval(f, n.Y).(bool)

	case ir.ONOT:
		return !in.eval(f, n.(*ir.UnaryExpr).X).(bool)
	case ir.OPLUS:
		return in.eval(f, n.(*ir.UnaryExpr).X)
	case ir.ONEG:
		switch x := in.eval(f, n.(*ir.UnaryExpr).X).(type) {
		case int64:
			return norm(n.Type(), -x)
		case float64:
			return -x
		}
	case ir.OBITNOT:
		if x, ok := in.eval(f, n.(*ir.UnaryExpr).X).(int64); ok {
			return norm(n.Type(), ^x)
		}

	case ir.OCONV, ir.OCONVNOP:
		n := n.(*ir.ConvExpr)
		if to, from := n.Type(), n.X.Type(); isUptr(to) || isUptr(from) {
			return in.convPtr(n, to, from, in.eval(f, n.X))
		}
		return in.conv(n, n.Type(), n.X.Type(), in.eval(f, n.X))

	case ir.OUNSAFEADD:
		n := n.(*ir.BinaryExpr)
		p, ok := in.eval(f, n.X).(uptr)
		off, ok2 := in.eval(f, n.Y).(int64)
		if !ok || !ok2 {
			break
		}
		return in.addPtr(n, p, off)

	case ir.OCONVIFACE:
		n := n.(*ir.ConvExpr)
		x := in.eval(f, n.X)
		if t := n.X.Type(); !t.IsInterface() {
			if t.IsUntyped() || t.HasShape() {
				break
			}
			return iface{t, x}
		}
		return x

	case ir.ODOTTYPE:
		n := n.(*ir.TypeAssertExpr)
		v, ok := in.assert(n, in.eval(f, n.X).(iface), n.Type())
		if !ok {
			in.panics(n, "interface conversion")
		}
		return v

	case ir.OCALLINTER:
		return in.callInter(f, n.(*ir.CallExpr))

	case ir.OSTR2BYTES:
		s := in.eval(f, n.(*ir.ConvExpr).X).(string)
		in.step(n, int64(len(s)))
		e := make([]value, len(s))
		for i := range e {
			e[i] = int64(s[i])
		}
		return slice{e}
	case ir.OSTR2RUNES:
		s := in.eval(f, n.(*ir.ConvExpr).X).(string)
		in.step(n, int64(len(s)))
		e := []value{}
		for _, r := range s {
			e = append(e, int64(r))
		}
		return slice{e[:len(e):len(e)]}
	case ir.OBYTES2STR:
		e := in.eval(f, n.(*ir.ConvExpr).X).(slice).e
		in.step(n, int64(len(e)))
		b := make([]byte, len(e))
		for i, c := range e {
			b[i] = byte(c.(int64))
		}
		return string(b)
	case ir.ORUNES2STR:
		e := in.eval(f, n.(*ir.ConvExpr).X).(slice).e
		in.step(n, int64(len(e)))
		var b []byte
		for _, c := range e {
			b = utf8.AppendRune(b, rune(c.(int64)))
		}
		return string(b)
	case ir.ORUNESTR:
		n := n.(*ir.ConvExpr)
		x := in.eval(f, n.X).(int64)
		if !n.X.Type().IsSigned() && uint64(x) > utf8.MaxRune || x < 0 || x > utf8.MaxRune {
			return string(utf8.RuneError)
		}
		return string(rune(x))

	case ir.OLEN, ir.OCAP:
		n := n.(*ir.UnaryExpr)
		t := n.X.Type()
		if t.IsPtr() {
			t = t.Elem()
		}
		switch {
		case t.IsArray():
			in.eval(f, n.X)
			return t.NumElem()
		case t.IsMap():
			if _, ok := in.eval(f, n.X).(null); ok && n.Op() == ir.OLEN {
				return int64(0)
			}
		case t.IsString():
			return int64(len(in.eval(f, n.X).(string)))
		case t.IsSlice():
			e := in.eval(f, n.X).(slice).e
			if n.Op() == ir.OCAP {
				return int64(cap(e))
			}
			return int64(len(e))
		}

	case ir.OINDEX:
		n := n.(*ir.IndexExpr)
		switch t := n.X.Type(); {
		case t.IsString():
			s := in.eval(f, n.X).(string)
			return int64(s[in.index(f, n.Index, len(s))])
		case t.IsSlice():
			e := in.eval(f, n.X).(slice).e
			return in.copyVal(n, e[in.index(f, n.Index, len(e))])
		case t.IsArray():
			if ir.IsAddressable(n.X) {
				r := in.addr(f, n)
				return in.copyVal(n, r.s[r.i])
			}
			e := in.eval(f, n.X).(*agg).e
			return e[in.index(f, n.Index, len(e))]
		}

	case ir.ODOT:
		n := n.(*ir.SelectorExpr)
		if !n.X.Type().IsStruct() {
			break
		}
		if ir.IsAddressable(n) {
			r := in.addr(f, n)
			return in.copyVal(n, r.s[r.i])
		}
		return in.eval(f, n.X).(*agg).e[in.fieldIndex(n, n.X.Type(), n.Selection)]

	case ir.ODOTPTR, ir.ODEREF:
		r := in.addr(f, n)
		return in.copyVal(n, r.s[r.i])

	case ir.OADDR:
		return in.addr(f, n.(*ir.AddrExpr).X)
	case ir.OPTRLIT:
		return ref{s: []value{in.eval(f, n.(*ir.AddrExpr).X)}}
	case ir.ONEW:
		n := n.(*ir.UnaryExpr)
		if n.X != nil && n.X.Op() != ir.OTYPE {
			return ref{s: []value{in.eval(f, n.X)}}
		}
		return ref{s: []value{in.zero(n, n.Type().Elem())}}

	case ir.OARRAYLIT, ir.OSLICELIT:
		n := n.(*ir.CompLitExpr)
		t := n.Type()
		length := n.Len
		if t.IsArray() {
			length = t.NumElem()
		}
		in.step(n, length)
		e := make([]value, length)
		set := make([]bool, length)
		i := int64(0)
		for _, el := range n.List {
			if el.Op() == ir.OKEY {
				kv := el.(*ir.KeyExpr)
				k, ok := in.eval(f, kv.Key).(int64)
				if !ok {
					in.unsupported(n, "key")
				}
				i = k
				el = kv.Value
			}
			if i < 0 || i >= length {
				in.unsupported(n, "key")
			}
			e[i] = in.eval(f, el)
			set[i] = true
			i++
		}
		for i := range e {
			if !set[i] {
				e[i] = in.zero(n, t.Elem())
			}
		}
		if t.IsArray() {
			return &agg{e}
		}
		return slice{e}

	case ir.OSTRUCTLIT:
		n := n.(*ir.CompLitExpr)
		a := in.zero(n, n.Type()).(*agg)
		for _, el := range n.List {
			kv, ok := el.(*ir.StructKeyExpr)
			if !ok {
				in.unsupported(n, "struct literal")
			}
			a.e[in.fieldIndex(n, n.Type(), kv.Field)] = in.eval(f, kv.Value)
		}
		return a

	case ir.OMAKESLICE:
		n := n.(*ir.MakeExpr)
		length := in.eval(f, n.Len).(int64)
		capacity := length
		if n.Cap != nil {
			capacity = in.eval(f, n.Cap).(int64)
		}
		if length < 0 || capacity < length {
			in.panics(n, "make: out of range")
		}
		in.step(n, capacity)
		e := make([]value, capacity)
		for i := range e {
			e[i] = in.zero(n, n.Type().Elem())
		}
		return slice{e[:length]}

	case ir.OSLICE, ir.OSLICEARR, ir.OSLICESTR, ir.OSLICE3, ir.OSLICE3ARR:
		return in.slice(f, n.(*ir.SliceExpr))

	case ir.OAPPEND:
		return in.append(f, n.(*ir.CallExpr))

	case ir.OCOPY:
		n := n.(*ir.BinaryExpr)
		dst := in.eval(f, n.X).(slice).e
		var src []value
		switch y := in.eval(f, n.Y).(type) {
		case string:
			in.step(n, int64(len(y)))
			for i := 0; i < len(y); i++ {
				src = append(src, int64(y[i]))
			}
		case slice:
			in.step(n, int64(len(y.e)))
			for _, v := range y.e {
				src = append(src, in.copyVal(n, v))
			}
		}
		c := min(len(dst), len(src))
		for i := 0; i < c; i++ {
			assign(dst, i, src[i])
		}
		return int64(c)

	case ir.OMIN, ir.OMAX:
		n := n.(*ir.CallExpr)
		t := n.Type()
		if !t.IsInteger() && !t.IsString() {
			break
		}
		less := func(x, y value) bool {
			switch x := x.(type) {
			case string:
				return x < y.(string)
			case int64:
				if t.IsSigned() {
					return x < y.(int64)
				}
				return uint64(x) < uint64(y.(int64))
			}
			in.unsupported(n, "min")
			return false
		}
		var m value
		for i, a := range n.Args {
			v := in.eval(f, a)
			if i == 0 || n.Op() == ir.OMIN && less(v, m) || n.Op() == ir.OMAX && less(m, v) {
				m = v
			}
		}
		return m

	case ir.OCALLFUNC:
		return in.call(f, n.(*ir.CallExpr))
	}
	in.unsupported(n, n.Op().String())
	return nil
}

func cmp[T int64 | uint64 | float64 | string](x, y T) int {
	switch {
	case x < y:
		return -1
	case x > y:
		return +1
	}
	return 0
}

func (in *interp) binary(n ir.Node, op ir.Op, t *types.Type, x, y value, yt *types.Type) value {
	switch x := x.(type) {
	case addr:
		if op == ir.OSUB {
			return norm(t, in.addrDiff(n, x, y))
		}
	case string:
		if op == ir.OADD {
			s := x + y.(string)
			in.step(n, int64(len(s)/8))
			return s
		}
	case float64:
		y := y.(float64)
		switch op {
		case ir.OADD:
			return roundFloat(t, x+y)
		case ir.OSUB:
			return roundFloat(t, x-y)
		case ir.OMUL:
			return roundFloat(t, x*y)
		case ir.ODIV:
			return roundFloat(t, x/y)
		}
	case int64:
		if !t.IsInteger() {
			break
		}
		y := y.(int64)
		signed := t.IsSigned()
		switch op {
		case ir.OADD:
			return norm(t, x+y)
		case ir.OSUB:
			return norm(t, x-y)
		case ir.OMUL:
			return norm(t, x*y)
		case ir.OAND:
			return x & y
		case ir.OOR:
			return x | y
		case ir.OXOR:
			return norm(t, x^y)
		case ir.OANDNOT:
			return x &^ y
		case ir.ODIV, ir.OMOD:
			if y == 0 {
				in.panics(n, "division by zero")
			}
			if signed {
				if y == -1 { // the one overflow, which wraps
					if op == ir.OMOD {
						return int64(0)
					}
					return norm(t, -x)
				}
				if op == ir.OMOD {
					return x % y
				}
				return x / y
			}
			if op == ir.OMOD {
				return int64(uint64(x) % uint64(y))
			}
			return int64(uint64(x) / uint64(y))
		case ir.OLSH, ir.ORSH:
			if yt.IsSigned() && y < 0 {
				in.panics(n, "negative shift amount")
			}
			c := uint64(y)
			if op == ir.OLSH {
				return norm(t, x<<c)
			}
			if signed {
				return x >> c
			}
			return int64(uint64(x) >> c)
		}
	}
	in.unsupported(n, op.String())
	return nil
}

func (in *interp) conv(n ir.Node, to, from *types.Type, v value) value {
	switch v := v.(type) {
	case int64:
		if !from.IsInteger() && !from.IsUntyped() {
			break
		}
		switch {
		case to.IsInteger():
			return norm(to, v)
		case to.IsFloat():
			unsigned := from.IsInteger() && !from.IsSigned()
			if to.Kind() == types.TFLOAT32 {
				if unsigned {
					return float64(float32(uint64(v)))
				}
				return float64(float32(v))
			}
			if unsigned {
				return float64(uint64(v))
			}
			return float64(v)
		}
	case float64:
		switch {
		case to.IsFloat():
			return roundFloat(to, v)
		case to.IsInteger():
			// Out of range, the result depends on the machine.
			t := math.Trunc(v)
			if to.IsSigned() {
				if x := int64(t); t >= -(1<<63) && t < 1<<63 && norm(to, x) == x {
					return x
				}
			} else if x := uint64(t); t >= 0 && t < 1<<64 && norm(to, int64(x)) == int64(x) {
				return int64(x)
			}
			in.unsupported(n, "conversion of a float out of range")
		}
	case bool:
		if to.IsBoolean() {
			return v
		}
	case string:
		if to.IsString() {
			return v
		}
	case slice:
		if to.IsSlice() {
			return v
		}
	case *agg:
		if to.IsArray() || to.IsStruct() {
			return v
		}
	case ref:
		if to.IsPtr() && from.IsPtr() {
			return v
		}
	case null:
		if to.Kind() == from.Kind() {
			return v
		}
	case addr:
		// C subtracts pointers as integers.
		if to.IsInteger() && to.Size() >= from.Size() {
			return v
		}
	case iface:
		if to.IsInterface() {
			return v
		}
	}
	in.unsupported(n, "conversion")
	return nil
}

func (in *interp) slice(f *frame, n *ir.SliceExpr) value {
	bound := func(e ir.Node, def int) int {
		if e == nil {
			return def
		}
		i := in.eval(f, e).(int64)
		if i < 0 || i > math.MaxInt32 {
			in.panics(n, "slice bounds out of range")
		}
		return int(i)
	}
	t := n.X.Type()
	if t.IsString() {
		s := in.eval(f, n.X).(string)
		lo := bound(n.Low, 0)
		hi := bound(n.High, len(s))
		if lo > hi || hi > len(s) {
			in.panics(n, "slice bounds out of range")
		}
		return s[lo:hi]
	}
	var e []value
	switch {
	case t.IsSlice():
		e = in.eval(f, n.X).(slice).e
	case t.IsPtr() && t.Elem().IsArray():
		r := in.deref(f, n.X)
		e = r.s[r.i].(*agg).e
	default:
		in.unsupported(n, "slice")
	}
	lo := bound(n.Low, 0)
	hi := bound(n.High, len(e))
	max := bound(n.Max, cap(e))
	if lo > hi || hi > max || max > cap(e) {
		in.panics(n, "slice bounds out of range")
	}
	return slice{e[lo:hi:max]}
}

func (in *interp) append(f *frame, n *ir.CallExpr) value {
	s := in.eval(f, n.Args[0]).(slice)
	var add []value
	if n.IsDDD {
		switch y := in.eval(f, n.Args[1]).(type) {
		case string:
			for i := 0; i < len(y); i++ {
				add = append(add, int64(y[i]))
			}
		case slice:
			for _, v := range y.e {
				add = append(add, in.copyVal(n, v))
			}
		}
	} else {
		for _, a := range n.Args[1:] {
			add = append(add, in.eval(f, a))
		}
	}
	in.step(n, int64(len(add)))
	if len(add) == 0 {
		return s
	}
	e := s.e
	l := len(e)
	if need := l + len(add); need <= cap(e) {
		e = e[:need]
	} else {
		// How much room an append makes is not Go's to say.
		c := max(2*cap(e), need)
		in.step(n, int64(c))
		e = make([]value, need, c)
		for i, v := range s.e {
			e[i] = in.copyVal(n, v)
		}
		spare := e[need:c]
		for i := range spare {
			spare[i] = in.zero(n, n.Type().Elem())
		}
	}
	for i, v := range add {
		assign(e, l+i, v)
	}
	return slice{e}
}

func (in *interp) call(f *frame, n *ir.CallExpr) value {
	name := ir.StaticCalleeName(n.Fun)
	if name == nil || name.Func == nil {
		in.unsupported(n, "indirect call")
	}
	fn := name.Func
	if t := staticTypeOf(in.gd, n); t != nil {
		return iface{n.Type(), rtype{t}}
	}
	if t := in.allocOf(n); t != nil {
		size, ok := in.eval(f, n.Args[1]).(int64)
		if !ok || uint64(size) > callSteps {
			in.unsupported(n, "malloc")
		}
		return in.typed(n, uptr{raw: &rawMem{n: size}}, t).r
	}
	args := make([]value, len(n.Args))
	for i, a := range n.Args {
		args[i] = in.eval(f, a)
	}
	if v, ok := in.native(n, fn, args); ok {
		return v
	}
	res := in.callFunc(n, fn, args)
	if len(res) == 1 {
		return res[0]
	}
	return tuple(res)
}

func (in *interp) callFunc(n ir.Node, fn *ir.Func, args []value) []value {
	b := in.st.body(in.gd, fn)
	if b == nil {
		in.unsupported(n, "call of "+ir.PkgFuncName(fn))
	}
	if len(args) != len(b.params) {
		in.unsupported(n, "arguments")
	}
	if in.depth++; in.depth > maxDepth {
		in.unsupported(n, "recursion too deep")
	}
	f := &frame{vars: make(map[*ir.Name][]value, len(b.params)+len(b.results)+4), results: b.results}
	for i, p := range b.params {
		f.vars[p] = []value{args[i]}
	}
	for _, r := range b.results {
		f.vars[r] = []value{in.zero(n, r.Type())}
	}
	switch in.execList(f, b.fn.Body) {
	case cNext, cReturn:
	default:
		in.unsupported(n, "branch")
	}
	in.depth--
	res := make([]value, len(b.results))
	for i, r := range b.results {
		res[i] = f.vars[r][0]
	}
	return res
}

// native evaluates the calls of functions of the library that are
// what the machine does, which their bodies say with unsafe or with
// tables.
func (in *interp) native(n *ir.CallExpr, fn *ir.Func, args []value) (value, bool) {
	sym := fn.Sym()
	if sym == nil || sym.Pkg == nil {
		return nil, false
	}
	switch sym.Pkg.Path {
	case "reflect":
		return in.reflectCall(n, fn, sym.Name, args)
	case "internal/c23":
		return in.c23Call(n, fn, sym.Name, args)
	case "math":
		if len(args) != 1 {
			break
		}
		x, _ := args[0].(float64)
		float32s := fn.Type().Result(0).Type.Kind() == types.TFLOAT32
		switch sym.Name {
		case "Sqrt", "sqrt":
			// Rounded as it must be, also when to a float32 afterwards.
			if !float32s {
				return math.Sqrt(x), true
			}
		case "Floor", "floor":
			return math.Floor(x), true
		case "Ceil", "ceil":
			return math.Ceil(x), true
		case "Trunc", "trunc":
			return math.Trunc(x), true
		case "Abs":
			return math.Abs(x), true
		case "Float64bits":
			return int64(math.Float64bits(args[0].(float64))), true
		case "Float64frombits":
			return math.Float64frombits(uint64(args[0].(int64))), true
		case "Float32bits":
			return int64(math.Float32bits(float32(args[0].(float64)))), true
		case "Float32frombits":
			x := math.Float32frombits(uint32(args[0].(int64)))
			if x != x {
				// A float64 does not hold the bits of a float32 NaN.
				in.unsupported(n, "NaN")
			}
			return float64(x), true
		}
	case "math/bits":
		switch sym.Name {
		case "Mul64":
			hi, lo := bits.Mul64(uint64(args[0].(int64)), uint64(args[1].(int64)))
			return tuple{int64(hi), int64(lo)}, true
		case "Add64":
			sum, carry := bits.Add64(uint64(args[0].(int64)), uint64(args[1].(int64)), uint64(args[2].(int64)))
			return tuple{int64(sum), int64(carry)}, true
		case "RotateLeft", "RotateLeft8", "RotateLeft16", "RotateLeft32", "RotateLeft64":
			t := fn.Type().Param(0).Type
			size := uint64(t.Size()) * 8
			x := uint64(args[0].(int64))
			k := uint64(args[1].(int64)) & (size - 1)
			return norm(t, int64(x<<k|x>>(size-k))), true
		}
		if len(args) != 1 {
			break
		}
		x, ok := args[0].(int64)
		if !ok {
			break
		}
		size := int(fn.Type().Param(0).Type.Size()) * 8
		u := uint64(x) // extended with zeros: the parameter is unsigned
		switch sym.Name {
		case "LeadingZeros", "LeadingZeros8", "LeadingZeros16", "LeadingZeros32", "LeadingZeros64":
			return int64(bits.LeadingZeros64(u) - (64 - size)), true
		case "TrailingZeros", "TrailingZeros8", "TrailingZeros16", "TrailingZeros32", "TrailingZeros64":
			if u == 0 {
				return int64(size), true
			}
			return int64(bits.TrailingZeros64(u)), true
		case "OnesCount", "OnesCount8", "OnesCount16", "OnesCount32", "OnesCount64":
			return int64(bits.OnesCount64(u)), true
		case "Len", "Len8", "Len16", "Len32", "Len64":
			return int64(bits.Len64(u)), true
		}
	}
	return nil, false
}

func (in *interp) execList(f *frame, list ir.Nodes) ctl {
	for _, n := range list {
		if c := in.exec(f, n); c != cNext {
			return c
		}
	}
	return cNext
}

// loopCtl says what a loop labelled label does after its body ended with c.
func (in *interp) loopCtl(c ctl, label *types.Sym) (leave bool, out ctl) {
	switch c {
	case cBreak, cContinue:
		if in.label != nil && in.label != label {
			return true, c
		}
		in.label = nil
		return c == cBreak, cNext
	case cReturn:
		return true, c
	case cFall:
		return true, c
	}
	return false, cNext
}

func (in *interp) define(f *frame, n ir.Node, v value) {
	if ir.IsBlank(n) {
		return
	}
	name, ok := n.(*ir.Name)
	if !ok || f.vars == nil {
		in.unsupported(n, "definition")
	}
	f.vars[name] = []value{v}
}

func (in *interp) exec(f *frame, n ir.Node) ctl {
	in.step(n, 1)
	switch n.Op() {
	case ir.OAS, ir.OAS2, ir.OAS2FUNC, ir.OAS2DOTTYPE, ir.OASOP, ir.ODCL, ir.OBLOCK, ir.OIF, ir.OFOR, ir.ORANGE, ir.OSWITCH,
		ir.ORETURN, ir.OBREAK, ir.OCONTINUE, ir.OFALL, ir.OLABEL:
		if init := n.Init(); len(init) != 0 {
			if c := in.execList(f, init); c != cNext {
				in.unsupported(n, "init")
			}
		}
	}
	switch n.Op() {
	case ir.ODCL:
		n := n.(*ir.Decl)
		in.define(f, n.X, in.zero(n, n.X.Type()))
		return cNext

	case ir.OAS:
		n := n.(*ir.AssignStmt)
		if ir.IsBlank(n.X) {
			if n.Y != nil {
				in.eval(f, n.Y)
			}
			return cNext
		}
		if name, ok := n.X.(*ir.Name); ok && n.Def && name.Defn == n {
			if n.Y == nil {
				in.define(f, name, in.zero(n, name.Type()))
			} else {
				in.define(f, name, in.eval(f, n.Y))
			}
			return cNext
		}
		r := in.addr(f, n.X)
		if n.Y == nil {
			in.store(n, r, in.zero(n, n.X.Type()))
		} else {
			in.store(n, r, in.eval(f, n.Y))
		}
		return cNext

	case ir.OAS2, ir.OAS2FUNC, ir.OAS2DOTTYPE:
		n := n.(*ir.AssignListStmt)
		refs := make([]ref, len(n.Lhs))
		for i, l := range n.Lhs {
			if ir.IsBlank(l) {
				continue
			}
			if name, ok := l.(*ir.Name); ok && n.Def && name.Defn == n {
				continue
			}
			refs[i] = in.addr(f, l)
		}
		var vals []value
		if n.Op() == ir.OAS2FUNC {
			t, ok := in.eval(f, n.Rhs[0]).(tuple)
			if !ok {
				in.unsupported(n, "results")
			}
			vals = t
		} else if n.Op() == ir.OAS2DOTTYPE {
			a := n.Rhs[0].(*ir.TypeAssertExpr)
			v, ok := in.assert(n, in.eval(f, a.X).(iface), a.Type())
			if !ok {
				v = in.zero(n, a.Type())
			}
			vals = []value{v, ok}
		} else {
			for _, r := range n.Rhs {
				vals = append(vals, in.eval(f, r))
			}
		}
		if len(vals) != len(n.Lhs) {
			in.unsupported(n, "assignment")
		}
		for i, l := range n.Lhs {
			if refs[i].s != nil {
				in.store(n, refs[i], vals[i])
			} else {
				in.define(f, l, vals[i])
			}
		}
		return cNext

	case ir.OASOP:
		n := n.(*ir.AssignOpStmt)
		r := in.addr(f, n.X)
		y := in.eval(f, n.Y)
		in.store(n, r, in.binary(n, n.AsOp, n.X.Type(), r.s[r.i], y, n.Y.Type()))
		return cNext

	case ir.OBLOCK:
		return in.execList(f, n.(*ir.BlockStmt).List)

	case ir.OIF:
		n := n.(*ir.IfStmt)
		if in.eval(f, n.Cond).(bool) {
			return in.execList(f, n.Body)
		}
		return in.execList(f, n.Else)

	case ir.OFOR:
		n := n.(*ir.ForStmt)
		var fresh []*ir.Name // the variables that each iteration has its own of
		if n.DistinctVars {
			for _, s := range n.Init() {
				switch s := s.(type) {
				case *ir.AssignStmt:
					if name, ok := s.X.(*ir.Name); ok && s.Def && name.Defn == s && !ir.IsBlank(name) {
						fresh = append(fresh, name)
					}
				case *ir.AssignListStmt:
					for _, l := range s.Lhs {
						if name, ok := l.(*ir.Name); ok && s.Def && name.Defn == s && !ir.IsBlank(name) {
							fresh = append(fresh, name)
						}
					}
				case *ir.Decl:
					if !ir.IsBlank(s.X) {
						fresh = append(fresh, s.X)
					}
				}
			}
		}
		for {
			in.step(n, 1)
			if n.Cond != nil && !in.eval(f, n.Cond).(bool) {
				return cNext
			}
			if leave, c := in.loopCtl(in.execList(f, n.Body), n.Label); leave {
				return c
			}
			for _, name := range fresh {
				if s, ok := f.vars[name]; ok {
					f.vars[name] = []value{in.copyVal(n, s[0])}
				}
			}
			if n.Post != nil {
				if in.exec(f, n.Post) != cNext {
					in.unsupported(n, "branch")
				}
			}
		}

	case ir.ORANGE:
		return in.rangeStmt(f, n.(*ir.RangeStmt))

	case ir.OSWITCH:
		n := n.(*ir.SwitchStmt)
		var tag value
		at := -1
		if n.Tag != nil && n.Tag.Op() == ir.OTYPESW {
			at = in.typeSwitch(f, n)
		} else if n.Tag != nil {
			tag = in.eval(f, n.Tag)
		}
	clauses:
		for i, c := range n.Cases {
			if n.Tag != nil && n.Tag.Op() == ir.OTYPESW {
				break
			}
			if len(c.List) == 0 {
				if at < 0 {
					at = i
				}
				continue
			}
			for _, e := range c.List {
				v := in.eval(f, e)
				if tag == nil && v.(bool) || tag != nil && in.equal(n, tag, v) {
					at = i
					break clauses
				}
			}
		}
		for ; at >= 0 && at < len(n.Cases); at++ {
			switch c := in.execList(f, n.Cases[at].Body); c {
			case cFall:
				continue
			case cBreak:
				if in.label != nil && in.label != n.Label {
					return c
				}
				in.label = nil
				return cNext
			default:
				return c
			}
		}
		return cNext

	case ir.ORETURN:
		n := n.(*ir.ReturnStmt)
		if len(n.Results) == 0 {
			return cReturn
		}
		var vals []value
		if len(n.Results) == 1 && len(f.results) != 1 {
			t, ok := in.eval(f, n.Results[0]).(tuple)
			if !ok {
				in.unsupported(n, "results")
			}
			vals = t
		} else {
			for _, r := range n.Results {
				vals = append(vals, in.eval(f, r))
			}
		}
		if len(vals) != len(f.results) {
			in.unsupported(n, "results")
		}
		for i, r := range f.results {
			s := in.slot(f, r)
			assign(s, 0, vals[i])
		}
		return cReturn

	case ir.OBREAK, ir.OCONTINUE:
		in.label = n.(*ir.BranchStmt).Label
		if n.Op() == ir.OBREAK {
			return cBreak
		}
		return cContinue

	case ir.OFALL:
		return cFall

	case ir.OLABEL:
		return cNext

	case ir.OCALLFUNC, ir.OCALLINTER, ir.OCOPY:
		in.eval(f, n)
		return cNext

	case ir.OCLEAR:
		n := n.(*ir.UnaryExpr)
		if !n.X.Type().IsSlice() {
			break
		}
		e := in.eval(f, n.X).(slice).e
		in.step(n, int64(len(e)))
		for i := range e {
			assign(e, i, in.zero(n, n.X.Type().Elem()))
		}
		return cNext
	}
	in.unsupported(n, n.Op().String())
	return cNext
}

func (in *interp) rangeStmt(f *frame, n *ir.RangeStmt) ctl {
	set := func(dst ir.Node, v value) {
		if dst == nil || ir.IsBlank(dst) {
			return
		}
		if n.Def {
			in.define(f, dst, v)
			return
		}
		in.store(n, in.addr(f, dst), v)
	}
	body := func(k, v value) (bool, ctl) {
		in.step(n, 1)
		set(n.Key, k)
		if v != nil {
			set(n.Value, v)
		}
		return in.loopCtl(in.execList(f, n.Body), n.Label)
	}
	useValue := n.Value != nil && !ir.IsBlank(n.Value)

	t := n.X.Type()
	switch {
	case t.IsInteger():
		count := in.eval(f, n.X).(int64)
		kt := t
		if n.Key != nil {
			kt = n.Key.Type()
		}
		for i := int64(0); i < count; i++ {
			if leave, c := body(norm(kt, i), nil); leave {
				return c
			}
		}
	case t.IsString():
		s := in.eval(f, n.X).(string)
		for i, r := range s {
			if leave, c := body(int64(i), int64(r)); leave {
				return c
			}
		}
	case t.IsSlice(), t.IsArray(), t.IsPtr() && t.Elem().IsArray():
		var e []value
		switch {
		case t.IsSlice():
			e = in.eval(f, n.X).(slice).e
		case t.IsPtr():
			r := in.deref(f, n.X)
			e = r.s[r.i].(*agg).e
		case useValue:
			e = in.eval(f, n.X).(*agg).e // a copy
		default:
			in.eval(f, n.X)
			e = make([]value, t.NumElem())
		}
		for i := range e {
			var v value
			if useValue {
				v = in.copyVal(n, e[i])
			}
			if leave, c := body(int64(i), v); leave {
				return c
			}
		}
	default:
		in.unsupported(n, "range")
	}
	return cNext
}

// typeSwitch returns the index of the clause of the type switch n
// that is taken, having set its variable, or -1.
func (in *interp) typeSwitch(f *frame, n *ir.SwitchStmt) int {
	x := in.eval(f, n.Tag.(*ir.TypeSwitchGuard).X).(iface)
	if x.t != nil && x.t.IsInterface() {
		in.unsupported(n, "type switch on a reflect.Type")
	}
	at := -1
	var v value = x
clauses:
	for i, c := range n.Cases {
		if len(c.List) == 0 {
			at = i
			continue
		}
		for _, e := range c.List {
			if e.Op() == ir.ONIL {
				if x.t == nil {
					at, v = i, x
					break clauses
				}
				continue
			}
			if e.Op() != ir.OTYPE {
				in.unsupported(n, "type switch")
			}
			if cv, ok := in.assert(n, x, e.Type()); ok {
				at = i
				if len(c.List) == 1 {
					v = cv
				}
				break clauses
			}
		}
	}
	if at >= 0 && n.Cases[at].Var != nil {
		in.define(f, n.Cases[at].Var, v)
	}
	return at
}

// store stores v, which nothing else holds, in the slot that r points to.
func (in *interp) store(n ir.Node, r ref, v value) {
	if r.ro {
		in.panics(n, "store in constant data")
	}
	assign(r.s, r.i, v)
}
