// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package consteval

import (
	"reflect"
	"strings"

	"cmd/compile/internal/base"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/noder"
	"cmd/compile/internal/reflectdata"
	"cmd/compile/internal/typecheck"
	"cmd/compile/internal/types"
	"internal/abi"
)

// Package reflect is not interpreted: its functions read the type
// descriptors that the compiler has yet to write. The interpreter
// answers them itself, from the compiler's types, with what the
// descriptors will say.

// An iface is a value of an interface type. Its dynamic type is t,
// nil for the nil interface. A reflect.Type holds an rtype, and then
// t is not its dynamic type (*reflect.rtype, which the compiler may
// not know) but an interface type.
type iface struct {
	t *types.Type
	v value
}

// An rtype is the *reflect.rtype of the type t.
type rtype struct{ t *types.Type }

// An rvalue is a reflect.Value: the value v of type t. The zero
// reflect.Value has no t. ro is set for what was reached through a
// field that is not exported.
type rvalue struct {
	t  *types.Type
	v  value
	ro bool
}

func isReflect(t *types.Type, name string) bool {
	s := t.Sym()
	return s != nil && s.Name == name && s.Pkg != nil && s.Pkg.Path == "reflect"
}

// pureExpr reports whether evaluating n does nothing and cannot panic.
func pureExpr(n ir.Node) bool {
	return !ir.Any(n, func(n ir.Node) bool {
		switch n.Op() {
		case ir.ONAME, ir.OLITERAL, ir.ONIL, ir.OTYPE, ir.ODOT, ir.OCONV, ir.OCONVNOP, ir.OPAREN, ir.OADDR, ir.OPTRLIT,
			ir.OSTRUCTLIT, ir.OARRAYLIT, ir.OSLICELIT, ir.OKEY, ir.OSTRUCTKEY:
			return false
		}
		return true
	})
}

// staticTypeOf returns T if n is reflect.TypeFor[T](), or
// reflect.TypeOf(x) for an x of the type T, which is not an
// interface, such that the call's result does not depend on x's
// value. Otherwise it returns nil.
func staticTypeOf(gd *base.Invocation, n *ir.CallExpr) *types.Type {
	name := ir.StaticCalleeName(n.Fun)
	if name == nil || len(n.Args) != 1 {
		return nil
	}
	s := name.Sym()
	if s.Pkg == nil || s.Pkg.Path != "reflect" {
		return nil
	}
	arg := n.Args[0]
	var t *types.Type
	switch {
	case s.Name == "TypeOf" && arg.Op() == ir.OCONVIFACE:
		x := arg.(*ir.ConvExpr).X
		t = x.Type()
		if t == nil || t.IsInterface() || !pureExpr(x) {
			return nil
		}
	case strings.HasPrefix(s.Name, "TypeFor[") && arg.Op() == ir.OADDR:
		// The argument is the dictionary of the instance.
		dict, ok := arg.(*ir.AddrExpr).X.(*ir.Name)
		if !ok {
			return nil
		}
		targs := noder.DictTypeArgs(gd, dict)
		if len(targs) != 1 {
			return nil
		}
		t = targs[0]
	}
	if t == nil || t.HasShape() || t.IsUntyped() {
		return nil
	}
	return t
}

func (in *interp) assert(n ir.Node, i iface, t *types.Type) (value, bool) {
	if i.t == nil {
		return nil, false
	}
	if i.t.IsInterface() {
		// A reflect.Type.
		if types.Identical(i.t, t) || t.IsEmptyInterface() {
			return i, true
		}
		in.unsupported(n, "type assertion of a reflect.Type")
	}
	if t.IsInterface() {
		if typecheck.Implements(in.gd, i.t, t) {
			return i, true
		}
		return nil, false
	}
	if types.Identical(i.t, t) {
		return in.copyVal(n, i.v), true
	}
	return nil, false
}

// callInter calls the method of an interface's value.
func (in *interp) callInter(f *frame, n *ir.CallExpr) value {
	sel, ok := n.Fun.(*ir.SelectorExpr)
	if !ok || sel.Op() != ir.ODOTINTER {
		in.unsupported(n, "call")
	}
	recv := in.eval(f, sel.X).(iface)
	args := make([]value, len(n.Args))
	for i, a := range n.Args {
		args[i] = in.eval(f, a)
	}
	if recv.t == nil {
		in.panics(n, "nil pointer dereference")
	}
	if rt, ok := recv.v.(rtype); ok {
		return in.typeMethod(n, rt.t, sel.Sel.Name, args)
	}
	t := recv.t
	mt := types.ReceiverBaseType(t)
	if t.IsInterface() || mt == nil {
		in.unsupported(n, "method of "+t.String())
	}
	typecheck.CalcMethods(mt)
	m := typecheck.Lookdot1(in.gd, nil, sel.Sel, t, mt.AllMethods(), 0)
	if m == nil || !types.IsMethodApplicable(t, m) {
		in.unsupported(n, "method of "+t.String())
	}
	name, _ := m.Nname.(*ir.Name)
	if name == nil || name.Func == nil || name.Type().Recv() == nil {
		in.unsupported(n, "method of "+t.String())
	}
	self := recv.v
	switch rt := name.Type().Recv().Type; {
	case types.Identical(rt, t):
	case t.IsPtr() && types.Identical(rt, t.Elem()):
		r := self.(ref)
		if r.s == nil {
			in.panics(n, "nil pointer dereference")
		}
		self = in.copyVal(n, r.s[r.i])
	default:
		in.unsupported(n, "promoted method of "+t.String())
	}
	res := in.callFunc(n, name.Func, append([]value{in.copyVal(n, self)}, args...))
	if len(res) == 1 {
		return res[0]
	}
	return tuple(res)
}

// typeMethod is the method name of the reflect.Type of t.
func (in *interp) typeMethod(n ir.Node, t *types.Type, name string, args []value) value {
	if t.HasShape() || t.IsUntyped() || t.Kind() == types.TUNSAFEPTR {
		in.unsupported(n, "reflect.Type of "+t.String())
	}
	types.CalcSize(in.gd, t)
	k := reflectdata.ABIKindOfType(t)
	typ := func(t *types.Type) value { return iface{n.Type(), rtype{t}} }
	arg := func(length int) int {
		if len(args) != 1 {
			in.unsupported(n, "arguments")
		}
		i, ok := args[0].(int64)
		if !ok || i < 0 || i >= int64(length) {
			in.panics(n, "reflect: index out of range")
		}
		return int(i)
	}
	must := func(ok bool) {
		if !ok {
			in.panics(n, "reflect: "+name+" of "+t.String())
		}
	}
	switch name {
	case "Kind":
		return int64(k)
	case "String":
		return t.NameString()
	case "Name":
		// As reflect does, from the string.
		if t.Sym() == nil {
			return ""
		}
		s := t.NameString()
		i := len(s) - 1
		brackets := 0
		for i >= 0 && (s[i] != '.' || brackets != 0) {
			switch s[i] {
			case ']':
				brackets++
			case '[':
				brackets--
			}
			i--
		}
		return s[i+1:]
	case "PkgPath":
		if s := t.Sym(); s != nil && s.Pkg != nil && s.Pkg.Path != "go.builtin" {
			if s.Pkg.Path == "" {
				in.unsupported(n, "package path")
			}
			return s.Pkg.Path
		}
		return ""
	case "Size":
		return t.Size()
	case "Align", "FieldAlign":
		return int64(t.Alignment())
	case "Bits":
		must(k >= abi.Int && k <= abi.Complex128)
		return t.Size() * 8
	case "Comparable":
		return types.IsComparable(t)
	case "Elem":
		must(k == abi.Array || k == abi.Chan || k == abi.Map || k == abi.Pointer || k == abi.Slice)
		return typ(t.Elem())
	case "Key":
		must(k == abi.Map)
		return typ(t.Key())
	case "Len":
		must(k == abi.Array)
		return t.NumElem()
	case "NumField":
		must(k == abi.Struct)
		return int64(t.NumFields())
	case "Field":
		must(k == abi.Struct)
		return in.structField(n, t, arg(t.NumFields()))
	case "NumIn":
		must(k == abi.Func)
		return int64(len(userParams(t)))
	case "NumOut":
		must(k == abi.Func)
		return int64(t.NumResults())
	case "In":
		must(k == abi.Func)
		ps := userParams(t)
		return typ(ps[arg(len(ps))].Type)
	case "Out":
		must(k == abi.Func)
		return typ(t.Result(arg(t.NumResults())).Type)
	case "IsVariadic":
		must(k == abi.Func)
		ps := userParams(t)
		return len(ps) > 0 && ps[len(ps)-1].IsDDD()
	}
	in.unsupported(n, "reflect.Type."+name)
	return nil
}

// userParams returns the parameters of the function type t that the
// program wrote: not the buffers that the compiler adds for results.
func userParams(t *types.Type) []*types.Field {
	var ps []*types.Field
	for _, p := range t.Params() {
		if !p.IsOutBufParam() {
			ps = append(ps, p)
		}
	}
	return ps
}

// structField is the reflect.StructField of the field i of t.
func (in *interp) structField(n ir.Node, t *types.Type, i int) value {
	st := n.Type()
	f := t.Field(i)
	if !isReflect(st, "StructField") || f.Sym == nil || f.Sym.IsBlank() || f.Sym.Pkg == nil {
		in.unsupported(n, "reflect.StructField")
	}
	a := in.zero(n, st).(*agg)
	for j, sf := range st.Fields() {
		var v value
		switch sf.Sym.Name {
		case "Name":
			v = f.Sym.Name
		case "PkgPath":
			v = ""
			if !types.IsExported(f.Sym.Name) {
				if f.Sym.Pkg.Path == "" || f.Sym.Pkg.Path == "go.builtin" {
					in.unsupported(n, "package path")
				}
				v = f.Sym.Pkg.Path
			}
		case "Type":
			v = iface{sf.Type, rtype{f.Type}}
		case "Tag":
			v = f.Note
		case "Offset":
			v = f.Offset
		case "Index":
			v = slice{[]value{int64(i)}}
		case "Anonymous":
			v = f.Embedded != 0
		default:
			in.unsupported(n, "reflect.StructField")
		}
		a.e[j] = v
	}
	return a
}

// reflectCall is the function or method name of package reflect,
// or reports that the interpreter has none for it.
func (in *interp) reflectCall(n *ir.CallExpr, fn *ir.Func, name string, args []value) (value, bool) {
	result := func() *types.Type { return fn.Type().Result(0).Type }
	switch name {
	case "TypeOf":
		i := args[0].(iface)
		switch {
		case i.t == nil:
			return iface{}, true
		case i.t.IsInterface():
			in.unsupported(n, "reflect.TypeOf of a reflect.Type")
		}
		return iface{result(), rtype{i.t}}, true
	case "ValueOf":
		i := args[0].(iface)
		switch {
		case i.t == nil:
			return rvalue{}, true
		case i.t.IsInterface():
			in.unsupported(n, "reflect.ValueOf of a reflect.Type")
		}
		return rvalue{t: i.t, v: i.v}, true
	case "DeepEqual":
		return in.deepEqual(n, args[0], args[1], 0), true
	case "Kind.String":
		k := reflect.Kind(args[0].(int64))
		if k > reflect.UnsafePointer {
			return nil, false // its number, which is of the target's int
		}
		return k.String(), true
	case "StructTag.Get":
		return reflect.StructTag(args[0].(string)).Get(args[1].(string)), true
	case "StructTag.Lookup":
		s, ok := reflect.StructTag(args[0].(string)).Lookup(args[1].(string))
		return tuple{s, ok}, true
	case "StructField.IsExported":
		return nil, false // has a body that says it
	}
	if len(name) > 6 && name[:6] == "Value." && len(args) > 0 {
		if v, ok := args[0].(rvalue); ok {
			return in.valueMethod(n, result, v, name[6:], args[1:]), true
		}
	}
	return nil, false
}

// valueMethod is the method name of the reflect.Value v.
func (in *interp) valueMethod(n ir.Node, result func() *types.Type, v rvalue, name string, args []value) value {
	if v.t == nil {
		switch name {
		case "IsValid":
			return false
		case "Kind":
			return int64(abi.Invalid)
		}
		in.panics(n, "reflect: "+name+" of the zero Value")
	}
	t := v.t
	if t.HasShape() || t.Kind() == types.TUNSAFEPTR {
		in.unsupported(n, "reflect.Value of "+t.String())
	}
	k := reflectdata.ABIKindOfType(t)
	must := func(ok bool) {
		if !ok {
			in.panics(n, "reflect: "+name+" of "+t.String())
		}
	}
	arg := func(length int) int {
		if len(args) != 1 {
			in.unsupported(n, "arguments")
		}
		i, ok := args[0].(int64)
		if !ok || i < 0 || i >= int64(length) {
			in.panics(n, "reflect: index out of range")
		}
		return int(i)
	}
	signed := k >= abi.Int && k <= abi.Int64
	unsigned := k >= abi.Uint && k <= abi.Uintptr
	float := k == abi.Float32 || k == abi.Float64
	switch name {
	case "IsValid":
		return true
	case "Kind":
		return int64(k)
	case "Type":
		return iface{result(), rtype{t}}
	case "CanInt":
		return signed
	case "CanUint":
		return unsigned
	case "CanFloat":
		return float
	case "Int":
		must(signed)
		return v.v
	case "Uint":
		must(unsigned)
		return v.v
	case "Float":
		must(float)
		return v.v
	case "Bool":
		must(k == abi.Bool)
		return v.v
	case "String":
		if k == abi.String {
			return v.v
		}
		return "<" + t.NameString() + " Value>"
	case "Len":
		switch x := v.v.(type) {
		case string:
			return int64(len(x))
		case slice:
			return int64(len(x.e))
		case *agg:
			if k == abi.Array {
				return int64(len(x.e))
			}
		case null:
			if k == abi.Map || k == abi.Chan {
				return int64(0)
			}
		}
		must(false)
	case "Index":
		switch x := v.v.(type) {
		case string:
			return rvalue{types.Types[types.TUINT8], int64(x[arg(len(x))]), v.ro}
		case slice:
			return rvalue{t.Elem(), in.copyVal(n, x.e[arg(len(x.e))]), v.ro}
		case *agg:
			if k == abi.Array {
				return rvalue{t.Elem(), in.copyVal(n, x.e[arg(len(x.e))]), v.ro}
			}
		}
		must(false)
	case "NumField":
		must(k == abi.Struct)
		return int64(t.NumFields())
	case "Field":
		must(k == abi.Struct)
		i := arg(t.NumFields())
		f := t.Field(i)
		if f.Sym == nil {
			in.unsupported(n, "field")
		}
		return rvalue{f.Type, in.copyVal(n, v.v.(*agg).e[i]), v.ro || !types.IsExported(f.Sym.Name)}
	case "IsNil":
		switch x := v.v.(type) {
		case ref:
			return x.s == nil
		case slice:
			return x.e == nil
		case iface:
			return x.t == nil
		case null:
			return true
		}
		must(false)
	case "Elem":
		switch x := v.v.(type) {
		case ref:
			if x.s == nil {
				return rvalue{}
			}
			return rvalue{t.Elem(), in.copyVal(n, x.s[x.i]), v.ro}
		case iface:
			if x.t == nil {
				return rvalue{}
			}
			if !x.t.IsInterface() {
				return rvalue{x.t, x.v, v.ro}
			}
		}
		must(false)
	case "Interface":
		must(!v.ro)
		if x, ok := v.v.(iface); ok {
			return x
		}
		return iface{t, v.v}
	}
	in.unsupported(n, "reflect.Value."+name)
	return nil
}

// deepEqual is reflect.DeepEqual for what the interpreter has.
func (in *interp) deepEqual(n ir.Node, x, y value, depth int) bool {
	in.step(n, 1)
	if depth > 100 {
		in.unsupported(n, "reflect.DeepEqual of a deep value")
	}
	switch x := x.(type) {
	case iface:
		y := y.(iface)
		if x.t == nil || y.t == nil {
			return x.t == nil && y.t == nil
		}
		if x.t.IsInterface() || y.t.IsInterface() {
			in.unsupported(n, "reflect.DeepEqual of a reflect.Type")
		}
		return types.Identical(x.t, y.t) && in.deepEqual(n, x.v, y.v, depth+1)
	case *agg:
		y := y.(*agg)
		for i := range x.e {
			if !in.deepEqual(n, x.e[i], y.e[i], depth+1) {
				return false
			}
		}
		return true
	case slice:
		y := y.(slice)
		if (x.e == nil) != (y.e == nil) || len(x.e) != len(y.e) {
			return false
		}
		for i := range x.e {
			if !in.deepEqual(n, x.e[i], y.e[i], depth+1) {
				return false
			}
		}
		return true
	case ref:
		y := y.(ref)
		if x.s == nil || y.s == nil {
			return x.s == nil && y.s == nil
		}
		return &x.s[x.i] == &y.s[y.i] || in.deepEqual(n, x.s[x.i], y.s[y.i], depth+1)
	case int64, float64, bool, string, null:
		return in.equal(n, x, y)
	}
	in.unsupported(n, "reflect.DeepEqual")
	return false
}
