// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssagen

import (
	"internal/abi"
	"internal/buildcfg"
	"math"
	"strconv"

	"cmd/compile/internal/base"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/objw"
	"cmd/compile/internal/types"
	"cmd/internal/obj"
	"cmd/internal/obj/arm64"
)

// CreateGDUnsafe makes the code of a function that is the Godot engine's
// (the //gd:unsafe directive), and is whether fn is one.
//
// The function is called as a C function is, with the arguments and the
// results where Go has them, in registers: integers and pointers (up to
// sixteen words of arguments, two of results; a string or a slice is its
// words) and floating-point numbers (up to eight, four of results). C has the words of arguments after the eighth on
// the stack, where the engine puts them, as a word each: a function of C's
// that is to be called with more than eight has those as 64-bit integers
// or pointers (Apple's convention packs smaller ones). Nothing is done for the call, as the directive's
// name says: the goroutine is running Go for the scheduler (if the engine
// calls the program in it, or it is long, the caller has to see to that),
// and a pointer is the engine's only for as long as the caller keeps it.
//
// The name * is of the function whose address the last argument is, which
// the engine gave the program (a method of a class's, say): R27 has it at
// the SVC, which is $0xFFFC, and there is no name.
//
// For GOARCH=thasm the function is called by its name, which is in the
// code after the function, for the program's loader:
//
//	SVC $0xFFFE (0xFFFD with more than eight words of arguments)
//	RET
//	the name, and a zero, in words
//
// and the stack pointer is found again after the call by how far it is
// from the stack's end: the stack may be another, if the engine called the
// program and it grew (as in the runtime's hostCallLong).
//
// (Not a function that is inlined, though: one that short is quicker as
// the program's own code than as a call of the engine, as Float.Abs or
// Float.Sqrt. The inliner leaves out the ones that call a function that
// has the code, as Angle.Sin does: see inline.CanInline.)
//
// A function that has a //gd: comment naming one of the engine's that the
// program has in place of its own code (ir.GDBuiltin) is made so too, in
// place of its body: its floating-point arguments are made float64s, which
// is what the engine's function has, and so is its result made what the
// function returns.
func CreateGDUnsafe(gd *base.Invocation, fn *ir.Func) bool {
	engine, builtin := fn.GDUnsafe, false
	if engine == "" {
		if engine = ir.GDBuiltin(fn); engine == "" {
			return false
		}
		if fn.Body == nil || fn.Inl != nil {
			return false
		}
		builtin = true
		if gd.Flag.LowerM != 0 {
			gd.Logf("%v: %v is the engine's %s\n", ir.Line(gd, fn), fn.Nname, engine)
		}
	}
	if !buildcfg.Thasm {
		gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: not supported on %s/%s", buildcfg.GOOS, buildcfg.GOARCHName)
		return true
	}
	if fn.Type().Recv() != nil && !builtin {
		gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: a method cannot be a function of the engine's")
		return true
	}
	types.CalcSize(gd, fn.Type())
	// How many words of integers and pointers there are, and how many
	// floating-point numbers: each kind is in its own registers, in Go and
	// in C (which also has a struct of up to four floats of one size so).
	words := func(what string, fields []*types.Field, most, mostFloats int) (total, floats int) {
		for _, f := range fields {
			i, fl := f.Type.Registers()
			if i == math.MaxUint8 {
				gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: %s of type %v are not in registers", what, f.Type)
				return 0, 0
			}
			total += int(i)
			floats += int(fl)
		}
		if total > most {
			gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: %d words of %s (at most %d)", total, what, most)
		}
		if floats > mostFloats {
			gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: %d floating-point %s (at most %d)", floats, what, mostFloats)
		}
		return total, floats
	}
	// (Go has sixteen registers for arguments, C eight: the engine has the
	// words after the eighth where C does, on its stack, a word each.)
	call := int64(0xFFFE)
	ints, _ := words("arguments", fn.Type().RecvParams(), 16, 8)
	if ints > 8 {
		call = 0xFFFD
	}
	// The name * is of no function: the function is the one whose address
	// the last argument is (which C does not see: it is one more register
	// than the function's own are).
	indirect := engine == "*"
	if indirect {
		params := fn.Type().Params()
		// (The words after the eighth are left in their registers, R8 to
		// R15, for a function that reads them there, which C does not.)
		if len(params) == 0 || !params[len(params)-1].Type.IsUintptr() {
			gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe *: the last argument is the function's address, a uintptr")
			return true
		}
		call = 0xFFFC
	}
	if i, f := words("results", fn.Type().Results(), 2, 4); i != 0 && f != 0 {
		gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: results are integers or floating-point numbers, not both")
	}

	if builtin {
		// The body is not the function's code: nor are its variables the
		// function's (the debugging information is of the arguments).
		fn.Body = nil
		dcl := fn.Dcl[:0]
		for _, n := range fn.Dcl {
			if n.Class == ir.PPARAM || n.Class == ir.PPARAMOUT {
				dcl = append(dcl, n)
			}
		}
		fn.Dcl = dcl
		fn.ClosureVars = nil
	}
	fn.Pragma |= ir.Nosplit
	ir.InitLSym(gd, fn, true)
	fn.LSym.Func().FuncFlag |= abi.FuncFlagSPWrite // (as assembly that does is)
	pp := objw.NewProgs(gd, fn, nil)
	defer pp.Free(gd)
	pp.Text.To.Type = obj.TYPE_TEXTSIZE
	pp.Text.To.Val = int32(types.RoundUp(fn.Type().ArgWidth(), int64(types.RegSize)))
	pp.Text.To.Offset = 0

	reg := func(r int16) obj.Addr { return obj.Addr{Type: obj.TYPE_REG, Reg: r} }
	stackEnd := obj.Addr{Type: obj.TYPE_MEM, Reg: arm64.REGG, Offset: int64(types.PtrSize)} // g.stack.hi
	op := func(as obj.As, from obj.Addr, arg int16, to obj.Addr) {
		p := pp.Prog(gd, as)
		p.From, p.Reg, p.To = from, arg, to
	}
	if indirect {
		op(arm64.AMOVD, reg(arm64.REG_R0+int16(ints-1)), 0, reg(arm64.REGTMP))
	}
	if builtin {
		at := int16(0)
		for _, p := range fn.Type().RecvParams() {
			if !p.Type.IsFloat() {
				continue
			}
			if p.Type.Kind() == types.TFLOAT32 {
				op(arm64.AFCVTSD, reg(arm64.REG_F0+at), 0, reg(arm64.REG_F0+at))
			}
			at++
		}
	}
	op(arm64.AMOVD, stackEnd, 0, reg(arm64.REG_R19))
	op(arm64.AMOVD, reg(arm64.REGSP), 0, reg(arm64.REG_R20))
	op(arm64.ASUB, reg(arm64.REG_R20), arm64.REG_R19, reg(arm64.REG_R19))
	op(arm64.ASVC, obj.Addr{Type: obj.TYPE_CONST, Offset: call}, 0, obj.Addr{})
	op(arm64.AMOVD, stackEnd, 0, reg(arm64.REG_R20))
	op(arm64.ASUB, reg(arm64.REG_R19), arm64.REG_R20, reg(arm64.REG_R20))
	op(arm64.AMOVD, reg(arm64.REG_R20), 0, reg(arm64.REGSP))
	// (The frame pointer is the caller's, which is where its frame is
	// now: C kept the one of before.)
	op(arm64.ASUB, obj.Addr{Type: obj.TYPE_CONST, Offset: 8}, arm64.REGSP, reg(arm64.REGFP))
	if builtin {
		// (A struct of float32s is of the engine's float64s, each in its
		// register, as C returns them.)
		result, n := fn.Type().Result(0).Type, int16(1)
		if result.IsStruct() {
			n = int16(result.NumFields())
			if n > 0 {
				result = result.Field(0).Type
			}
		}
		if result.Kind() == types.TFLOAT32 {
			for i := int16(0); i < n; i++ {
				op(arm64.AFCVTDS, reg(arm64.REG_F0+i), 0, reg(arm64.REG_F0+i))
			}
		}
	}
	pp.Prog(gd, obj.ARET)
	if indirect {
		pp.Flush(gd)
		return true
	}
	if builtin {
		// (With how many numbers it is called: the engine's function may
		// have more arguments, which the program's does not give.)
		_, floats := words("arguments", fn.Type().RecvParams(), 16, 8)
		engine += "/" + strconv.Itoa(floats)
	}
	name := append([]byte(engine), 0)
	for len(name)%4 != 0 {
		name = append(name, 0)
	}
	for i := 0; i < len(name); i += 4 {
		word := int64(name[i]) | int64(name[i+1])<<8 | int64(name[i+2])<<16 | int64(name[i+3])<<24
		op(arm64.AWORD, obj.Addr{}, 0, obj.Addr{Type: obj.TYPE_CONST, Offset: word})
	}
	pp.Flush(gd)
	return true
}
