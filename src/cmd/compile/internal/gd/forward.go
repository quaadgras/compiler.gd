// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gd

import (
	"cmd/compile/internal/base"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/typecheck"
	"cmd/compile/internal/types"
	"cmd/internal/obj"
	"cmd/internal/objabi"
	"strings"
)

// markForwards finds the functions of the files that cmd/cc wrote that
// do nothing but call another function with what they were given, in
// the order they were given it, and return what it returns: the
// methods that a table of C++'s virtual functions has for its entries
// (cmd/cc's cxxvirt.go), most of which call the function of the class,
// or of a base, with the receiver for this. Such a function and the one
// it calls are called alike, so the linker uses the second wherever
// the first is named (an R_FORWARD at the first says which): the table
// then holds the function itself, and the program has no code and no
// entry in its function table for the hundred thousand between.
//
// It runs before inlining, after which the call is no longer there to
// see. The function keeps its body, for a linker that does not look.
func markForwards(gd *base.Invocation) {
	if !gd.CObjects || len(gd.CCFiles) == 0 || gd.Debug.GdNoForward != 0 || gd.Ctxt.Arch.Name == "wasm" {
		return
	}
	for _, fn := range typecheck.Target(gd).Funcs {
		if fn.Nname == nil || len(fn.Body) != 1 || fn.OClosure != nil || fn.Type().Recv() == nil {
			continue
		}
		if !gd.CCFiles[gd.Ctxt.PosTable.Pos(fn.Pos()).Base().Filename()] {
			continue
		}
		if target := forwardsTo(fn); target != nil {
			fn.Linksym().AddRel(gd.Ctxt, obj.Reloc{Type: objabi.R_FORWARD, Sym: target})
		}
	}
}

// forwardsTo returns the function that fn, a method, forwards to: its
// body is a call of it, or the return of one, whose arguments are the
// receiver and the parameters in their order, each as it is or as a
// pointer of another type, with no check.
func forwardsTo(fn *ir.Func) *obj.LSym {
	var x ir.Node
	switch s := fn.Body[0]; s.Op() {
	case ir.ORETURN:
		s := s.(*ir.ReturnStmt)
		if len(s.Results) != 1 {
			return nil
		}
		x = s.Results[0]
	case ir.OCALLFUNC:
		x = s
	default:
		return nil
	}
	sig := fn.Type()
	x, resConv := unconverted(x)
	if x == nil || x.Op() != ir.OCALLFUNC {
		return nil
	}
	call := x.(*ir.CallExpr)
	callee, ok := call.Fun.(*ir.Name)
	if !ok || callee.Op() != ir.ONAME || callee.Class != ir.PFUNC || callee.Func == nil || callee.Func == fn {
		return nil
	}
	if callee.Func.ABI != obj.ABIInternal || fn.ABI != obj.ABIInternal {
		return nil
	}
	csig := callee.Type()
	if csig.Recv() != nil || sig.NumOutBufs() != 0 || csig.NumOutBufs() != 0 || sig.IsVariadic() != csig.IsVariadic() || call.IsDDD != csig.IsVariadic() {
		return nil
	}
	params := append([]*types.Field{sig.Recv()}, sig.Params()...)
	if len(call.Args) != len(params) || len(csig.Params()) != len(params) {
		return nil
	}
	for i, a := range call.Args {
		a, conv := unconverted(a)
		if a == nil || a.Op() != ir.ONAME || a.(*ir.Name) != params[i].Nname {
			return nil
		}
		if !sameWord(params[i].Type, csig.Params()[i].Type, conv) {
			return nil
		}
	}
	switch {
	case sig.NumResults() != csig.NumResults() || sig.NumResults() > 1:
		return nil
	case sig.NumResults() == 0:
		if fn.Body[0].Op() != ir.OCALLFUNC {
			return nil
		}
	case fn.Body[0].Op() != ir.ORETURN || !sameWord(csig.Results()[0].Type, sig.Results()[0].Type, resConv):
		return nil
	}
	return callee.Linksym()
}

// unconverted is x without the conversions that make a pointer one of
// another type with no check, and whether there were any: Go's own
// between pointers to types that are laid out alike, one to a pointer
// to nothing (c23.Void), and internal/c23's As. Nil if x has a
// conversion that is checked, or that changes the value.
func unconverted(x ir.Node) (ir.Node, bool) {
	conv := false
	for {
		switch x.Op() {
		case ir.OCONVNOP:
			c := x.(*ir.ConvExpr)
			from, to := c.X.Type(), c.Type()
			switch {
			case from.IsPtr() && to.IsPtr() && types.Identical(from.Elem().Underlying(), to.Elem().Underlying()):
			case from.IsPtr() && to.IsUnsafePtr():
			case from.IsUnsafePtr() && to.IsPtr() && to.Elem().Size() == 0:
			default:
				return nil, false
			}
			x, conv = c.X, true
		case ir.OCALLFUNC:
			c := x.(*ir.CallExpr)
			f, ok := c.Fun.(*ir.Name)
			if !ok || f.Sym() == nil || f.Sym().Pkg == nil || f.Sym().Pkg.Path != "internal/c23" || !strings.HasPrefix(f.Sym().Name, "As[") || len(c.Args) == 0 {
				return x, conv
			}
			// (Its arguments are its dictionary, the pointer, and
			// a nil for where a result could be put.)
			var a ir.Node
			for _, arg := range c.Args {
				if arg.Op() == ir.ONIL || arg.Op() == ir.OADDR && arg.Type().IsPtr() && arg.Type().Elem().IsArray() {
					continue
				}
				if a != nil {
					return nil, false
				}
				a = arg
			}
			if a == nil || !a.Type().IsUnsafePtr() || !c.Type().IsPtr() {
				return nil, false
			}
			x, conv = a, true
		case ir.OPAREN:
			x = x.(*ir.ParenExpr).X
		default:
			if conv && !x.Type().IsPtr() && !x.Type().IsUnsafePtr() {
				return nil, false
			}
			return x, conv
		}
	}
}

// sameWord reports whether a value of type from is passed as one of
// type to is: the types are one, or both are pointers and the value
// was converted.
func sameWord(from, to *types.Type, conv bool) bool {
	if types.Identical(from, to) {
		return true
	}
	ptr := func(t *types.Type) bool { return t.IsPtr() || t.IsUnsafePtr() }
	return conv && ptr(from) && ptr(to)
}
