// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package inline

import (
	"go/constant"
	"internal/buildcfg"
	"math"
	"strconv"
	"strings"

	"cmd/compile/internal/base"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/typecheck"
	"cmd/compile/internal/types"
)

// gdDirectCall is, for a call of a method of the Godot engine's as
// graphics.gd's classes make it (GOOS=godot),
//
//	r_args := struct{ position Vector2.XY }{position}
//	object.CallShaped[T](method, shape, unsafe.Pointer(&r_args))
//
// what the call is replaced by, or nil. CallShaped has the engine call the
// method with the arguments it finds in memory, by the shape. Where the
// engine has a function that takes them in registers (graphics.gd's
// methodDirect has its address), that function is called, as a
// //gd:unsafe * function is, and nothing is packed by the program:
//
//	if f := gdunsafe.methodDirect(method); f != 0 {
//		r = gdunsafe.direct7(method, object, shape, signature, r_args.position, f) // by the count of words
//	} else {
//		r = object.CallShaped[T](method, shape, unsafe.Pointer(&r_args))
//	}
//
// The function has the method, the object, the shape and the signature in
// the first four registers of integers, then the arguments as Go passes
// them, each number of each struct in a register of its kind, and returns
// the result so. The signature says what the numbers are, three bits each
// from the lowest (see gdSignature): the four of the result first, then
// those of the arguments in their order.
//
// The arguments and the result are what registers hold: integers,
// pointers and floating-point numbers, and structs of them (eleven words
// of integers and pointers, eight floating-point numbers; a result of two
// words, or of four floating-point numbers). A bool or an integer of less
// than 32 bits is passed as a word; a call with one inside a struct is
// left as it is. The same is done for a call of
// graphics.gd/internal/jumponly.Call, which the classes have for methods
// that do next to nothing.
func gdDirectCall(gd *base.Invocation, callerfn *ir.Func, call *ir.CallExpr) *ir.InlinedCallExpr {
	if !buildcfg.Thasm || buildcfg.GOOS != "godot" || call.Op() != ir.OCALLFUNC || call.GDDirect || len(call.Args) != 5 {
		return nil
	}
	// (The object is the receiver, before the dictionary, or the first
	// argument of jumponly.Call, after it.)
	objectAt := 0
	switch fun := call.Fun.(type) {
	case *ir.SelectorExpr:
		if fun.Op() != ir.OMETHEXPR || !strings.HasPrefix(fun.Sel.Name, "CallShaped[") {
			return nil
		}
	case *ir.Name:
		if fun.Class != ir.PFUNC || fun.Sym().Pkg.Path != "graphics.gd/internal/jumponly" || !strings.HasPrefix(fun.Sym().Name, "Call[") {
			return nil
		}
		objectAt = 1
	default:
		return nil
	}
	object := call.Args[objectAt].Type()
	if object.Sym() == nil || object.Sym().Pkg.Path != "graphics.gd" || object.Sym().Name != "Object" {
		return nil
	}
	call.GDDirect = true // (the call is seen again, where it is what is done otherwise)

	// The arguments are the fields of a variable of the function's.
	packed := call.Args[4]
	for packed.Op() == ir.OCONVNOP {
		packed = packed.(*ir.ConvExpr).X
	}
	if packed.Op() != ir.OADDR {
		return nil
	}
	args, ok := packed.(*ir.AddrExpr).X.(*ir.Name)
	if !ok || args.Class != ir.PAUTO || !args.Type().IsStruct() {
		return nil
	}
	types.CalcSize(gd, object)
	ints, floats := 5, 0 // the method, the object, the shape, the signature and the function's address
	signature, at := uint64(0), uint(12)
	var params []*types.Type
	for _, f := range args.Type().Fields() {
		if !gdSignature(f.Type, &signature, &at) {
			return nil
		}
		t := gdWide(f.Type)
		i, fl := t.Registers()
		if i == math.MaxUint8 || gdNarrow(t) {
			return nil
		}
		ints += int(i)
		floats += int(fl)
		params = append(params, t)
	}
	if ints > 16 || floats > 8 {
		return nil
	}
	result := call.Type()
	types.CalcSize(gd, result)
	if result.Size() != 0 {
		i, fl := result.Registers()
		if i == math.MaxUint8 || i != 0 && fl != 0 || i > 2 || fl > 4 {
			return nil
		}
		at = 0
		if !gdSignature(result, &signature, &at) || at > 12 {
			return nil
		}
	}

	pos := call.Pos()
	uintptrType := types.Types[types.TUINTPTR]
	function := func(pkg *types.Pkg, name string, params []*types.Type, result *types.Type) *ir.Name {
		var in, out []*types.Field
		for _, t := range params {
			in = append(in, types.NewField(pos, nil, t))
		}
		if result != nil {
			out = append(out, types.NewField(pos, nil, result))
		}
		sym := pkg.Lookup(name)
		sym.SetFunc(true)
		fn := ir.NewNameAt(gd, pos, sym, types.NewSignature(gd, nil, in, out))
		fn.Class = ir.PFUNC
		return fn
	}
	temp := func(t *types.Type) *ir.Name { return typecheck.TempAt(gd, pos, callerfn, t) }
	stmt := func(n ir.Node) ir.Node { return typecheck.Stmt(gd, n) }
	callOf := func(fn *ir.Name, args ...ir.Node) ir.Node {
		return typecheck.Call(gd, pos, fn, args, false)
	}
	// (GDDirect on the call of the engine's function: walk's order keeps
	// what its arguments point to alive, as for a //gd:unsafe function,
	// which it is.)
	directOf := func(fn *ir.Name, args ...ir.Node) ir.Node {
		n := typecheck.Call(gd, pos, fn, args, false)
		n.(*ir.CallExpr).GDDirect = true
		return n
	}
	pkg := object.Sym().Pkg

	var body []ir.Node
	objectTemp, methodTemp, shapeTemp := temp(object), temp(call.Args[2].Type()), temp(call.Args[3].Type())
	body = append(body,
		stmt(ir.NewAssignStmt(gd, pos, objectTemp, call.Args[objectAt])),
		stmt(ir.NewAssignStmt(gd, pos, methodTemp, call.Args[2])),
		stmt(ir.NewAssignStmt(gd, pos, shapeTemp, call.Args[3])))
	call.Args[objectAt], call.Args[2], call.Args[3] = objectTemp, methodTemp, shapeTemp
	address := temp(uintptrType)
	body = append(body, stmt(ir.NewAssignStmt(gd, pos, address,
		callOf(function(pkg, "methodDirect", []*types.Type{methodTemp.Type()}, uintptrType), methodTemp))))

	res := temp(result)
	uint64Type := types.Types[types.TUINT64]
	direct := []ir.Node{methodTemp, objectTemp, shapeTemp, ir.NewBasicLit(gd, pos, uint64Type, constant.MakeUint64(signature))}
	params = append([]*types.Type{methodTemp.Type(), object, shapeTemp.Type(), uint64Type}, params...)
	for i, f := range args.Type().Fields() {
		var arg ir.Node = typecheck.DotField(gd, pos, args, i)
		if wide := gdWide(f.Type); wide != f.Type {
			// (A bool is a byte that is 0 or 1, which only the
			// compiler converts.)
			if f.Type.IsBoolean() {
				arg = ir.NewConvExpr(gd, pos, ir.OCONV, types.Types[types.TUINT8], arg)
				arg.SetTypecheck(1)
			}
			arg = typecheck.Expr(gd, ir.NewConvExpr(gd, pos, ir.OCONV, wide, arg))
		}
		direct = append(direct, arg)
	}
	direct = append(direct, address)
	params = append(params, uintptrType)
	var made ir.Node
	if result.Size() != 0 {
		made = ir.NewAssignStmt(gd, pos, res, directOf(function(pkg, "direct"+strconv.Itoa(ints), params, result), direct...))
	} else {
		made = directOf(function(pkg, "direct"+strconv.Itoa(ints), params, nil), direct...)
	}
	then := []ir.Node{made}
	otherwise := []ir.Node{ir.NewAssignStmt(gd, pos, res, call)}
	cond := ir.NewBinaryExpr(gd, pos, ir.ONE, address, ir.NewUintptr(gd, pos, 0))
	body = append(body, stmt(ir.NewIfStmt(gd, pos, cond, then, otherwise)))

	replaced := ir.NewInlinedCallExpr(gd, pos, body, []ir.Node{res})
	replaced.SetType(result)
	replaced.SetTypecheck(1)
	return replaced
}

// gdSignature adds the numbers of a value of type t to the signature of a
// call, from the bit at, and reports whether it could: 1 is a byte, 2 two
// bytes, 3 four and 4 eight of an integer (or a pointer), 5 a float32 and 6
// a float64.
func gdSignature(t *types.Type, signature *uint64, at *uint) bool {
	code := uint64(0)
	switch t.Kind() {
	case types.TBOOL, types.TINT8, types.TUINT8:
		code = 1
	case types.TINT16, types.TUINT16:
		code = 2
	case types.TINT32, types.TUINT32:
		code = 3
	case types.TINT64, types.TUINT64, types.TINT, types.TUINT, types.TUINTPTR, types.TPTR, types.TUNSAFEPTR:
		code = 4
	case types.TFLOAT32:
		code = 5
	case types.TFLOAT64:
		code = 6
	case types.TSTRUCT:
		for _, f := range t.Fields() {
			if !gdSignature(f.Type, signature, at) {
				return false
			}
		}
		return true
	case types.TARRAY:
		for range t.NumElem() {
			if !gdSignature(t.Elem(), signature, at) {
				return false
			}
		}
		return true
	default:
		return false
	}
	if *at+3 > 64 {
		return false
	}
	*signature |= code << *at
	*at += 3
	return true
}

// gdWide is the type that an argument of type t is passed as: a bool or an
// integer of less than 32 bits is a whole word, as C may read it.
func gdWide(t *types.Type) *types.Type {
	switch t.Kind() {
	case types.TBOOL, types.TUINT8, types.TUINT16:
		return types.Types[types.TUINT64]
	case types.TINT8, types.TINT16:
		return types.Types[types.TINT64]
	}
	return t
}

// gdNarrow reports whether a value of type t has a bool or an integer of
// less than 32 bits in a register.
func gdNarrow(t *types.Type) bool {
	switch t.Kind() {
	case types.TBOOL, types.TINT8, types.TUINT8, types.TINT16, types.TUINT16:
		return true
	case types.TSTRUCT:
		for _, f := range t.Fields() {
			if gdNarrow(f.Type) {
				return true
			}
		}
	case types.TARRAY:
		return t.NumElem() > 0 && gdNarrow(t.Elem())
	}
	return false
}
