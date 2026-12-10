// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssagen

import (
	"internal/abi"
	"internal/buildcfg"

	"cmd/compile/internal/base"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/liveness"
	"cmd/compile/internal/objw"
	"cmd/compile/internal/types"
	"cmd/internal/obj"
	"cmd/internal/obj/arm64"
	"cmd/internal/obj/x86"
)

// The kinds of a word of a call of the engine's (the runtime's godotcall
// has the same): how many bytes it is in memory, and what it is as C's
// argument or result.
const (
	gdU8 = 1 + iota
	gdU16
	gdU32
	gdWord
	gdI8
	gdI16
	gdI32
	gdF32
	gdF64
)

// gdWords appends the words of a value of type t at off, each a kind and
// where it is (kind | off<<8), and is whether t has only such: a struct or
// an array is its elements' words, a string its pointer and its length, a
// slice those and its capacity.
func gdWords(t *types.Type, off int64, out *[]uint32) bool {
	word := func(kind uint32, off int64) { *out = append(*out, kind|uint32(off)<<8) }
	switch t.Kind() {
	case types.TBOOL, types.TUINT8:
		word(gdU8, off)
	case types.TUINT16:
		word(gdU16, off)
	case types.TUINT32:
		word(gdU32, off)
	case types.TINT8:
		word(gdI8, off)
	case types.TINT16:
		word(gdI16, off)
	case types.TINT32:
		word(gdI32, off)
	case types.TFLOAT32:
		word(gdF32, off)
	case types.TFLOAT64:
		word(gdF64, off)
	case types.TINT, types.TUINT, types.TINT64, types.TUINT64, types.TUINTPTR, types.TPTR, types.TUNSAFEPTR, types.TFUNC, types.TCHAN, types.TMAP:
		word(gdWord, off)
	case types.TSTRING, types.TINTER:
		word(gdWord, off)
		word(gdWord, off+int64(types.PtrSize))
	case types.TSLICE:
		word(gdWord, off)
		word(gdWord, off+int64(types.PtrSize))
		word(gdWord, off+2*int64(types.PtrSize))
	case types.TSTRUCT:
		for _, f := range t.Fields() {
			if !gdWords(f.Type, off+f.Offset, out) {
				return false
			}
		}
	case types.TARRAY:
		for i := int64(0); i < t.NumElem(); i++ {
			if !gdWords(t.Elem(), off+i*t.Elem().Size(), out) {
				return false
			}
		}
	default:
		return false
	}
	return true
}

// createGDUnsafeNative makes the code of a //gd:unsafe function of a
// program that is linked with the engine (GOOS=godot, not GOARCH=thasm):
// the function is the engine's C function of that name, or for the name *
// the one whose address the last argument is.
//
// The function has its arguments in memory (ABI0: ssagen's GenABIWrappers),
// and calls the runtime's godotcall with where they are, the function's
// address, and what the words are (a symbol of the function's, in the
// read-only data: how many words of arguments, each, how many of results,
// each): godotcall calls the function as C does, on the thread's stack,
// and has the results in the function's.
//
// The arguments are up to sixteen words of integers and pointers and
// eight floating-point numbers. A result is one integer, pointer or
// floating-point number, or two words, or a struct of floating-point
// numbers of one size that is sixteen bytes or less (for arm64: of up to
// four numbers).
func createGDUnsafeNative(gd *base.Invocation, fn *ir.Func, engine string) bool {
	if buildcfg.GOOS != "godot" || buildcfg.GOARCH != "amd64" && buildcfg.GOARCH != "arm64" {
		gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: not supported on %s/%s", buildcfg.GOOS, buildcfg.GOARCHName)
		return true
	}
	if fn.Type().Recv() != nil {
		gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: a method cannot be a function of the engine's")
		return true
	}
	if fn.ABI != obj.ABI0 {
		gd.FatalfAt(fn.Pos(), "gd:unsafe: %v does not have its arguments in memory", fn)
	}
	types.CalcSize(gd, fn.Type())

	indirect := engine == "*"
	params := fn.Type().Params()
	if indirect {
		if len(params) == 0 || !params[len(params)-1].Type.IsUintptr() {
			gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe *: the last argument is the function's address, a uintptr")
			return true
		}
	}
	// (Where the arguments and the results are in memory.)
	ir.InitLSym(gd, fn, true)
	abiInfo := AbiForBodylessFuncStackMap(gd, fn).ABIAnalyzeFuncType(fn.Type())
	in, out := abiInfo.InParams(), abiInfo.OutParams()
	var args, results []uint32
	for i, p := range params {
		if indirect && i == len(params)-1 {
			break
		}
		if !gdWords(p.Type, int64(in[i].FrameOffset(gd, abiInfo)), &args) {
			gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: arguments of type %v are not words", p.Type)
			return true
		}
	}
	ints, floats := 0, 0
	for _, w := range args {
		if k := w & 0xff; k == gdF32 || k == gdF64 {
			floats++
		} else {
			ints++
		}
	}
	if ints > 16 {
		gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: %d words of arguments (at most 16)", ints)
	}
	if floats > 8 {
		gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: %d floating-point arguments (at most 8)", floats)
	}
	for i, r := range fn.Type().Results() {
		if !gdWords(r.Type, int64(out[i].FrameOffset(gd, abiInfo)), &results) {
			gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: results of type %v are not words", r.Type)
			return true
		}
	}
	if len(results) > 0 {
		first, ok := results[0]&0xff, true
		float := first == gdF32 || first == gdF64
		size := int64(0)
		for _, w := range results {
			k := w & 0xff
			switch {
			case float:
				ok = ok && k == first
				size += map[uint32]int64{gdF32: 4, gdF64: 8}[k]
			case len(results) > 1:
				ok = ok && k == gdWord
				size += 8
			}
		}
		// (C for arm64 has up to four floating-point numbers of a struct
		// each in a register.)
		if arm := buildcfg.GOARCH == "arm64" && float && len(results) <= 4; !ok || size > 16 && !arm {
			gd.ErrorfAt(fn.Pos(), 0, "gd:unsafe: the results are not what a function of C's returns in registers")
		}
	}

	// What the words are.
	desc := fn.Sym().Pkg.Lookup(ir.FuncName(fn) + ".gdunsafe").Linksym(gd)
	off := objw.Uint32(gd, desc, 0, uint32(len(args)))
	for _, w := range args {
		off = objw.Uint32(gd, desc, off, w)
	}
	off = objw.Uint32(gd, desc, off, uint32(len(results)))
	for _, w := range results {
		off = objw.Uint32(gd, desc, off, w)
	}
	objw.Global(gd, desc, int32(off), obj.RODATA|obj.LOCAL)

	liveness.WriteFuncMap(gd, fn, abiInfo)

	pp := objw.NewProgs(gd, fn, nil)
	defer pp.Free(gd)
	pp.Text.To.Type = obj.TYPE_TEXTSIZE
	pp.Text.To.Val = int32(types.RoundUp(fn.Type().ArgWidth(), int64(types.RegSize)))
	// The frame is where godotcall keeps its three arguments, which are
	// in registers, across what it calls (the space that a function has
	// above its return address for each: without it they were written
	// over the frame pointer that the function here saved).
	pp.Text.To.Offset = 3 * int64(types.RegSize)

	reg := func(r int16) obj.Addr { return obj.Addr{Type: obj.TYPE_REG, Reg: r} }
	op := func(as obj.As, from, to obj.Addr) {
		p := pp.Prog(gd, as)
		p.From, p.To = from, to
	}
	p := pp.Prog(gd, obj.AFUNCDATA)
	p.From = obj.Addr{Type: obj.TYPE_CONST, Offset: abi.FUNCDATA_ArgsPointerMaps}
	p.To = obj.Addr{Type: obj.TYPE_MEM, Name: obj.NAME_EXTERN, Sym: gd.Ctxt.Lookup(fn.LSym.Name + ".args_stackmap")}

	p = pp.Prog(gd, obj.AFUNCDATA)
	p.From = obj.Addr{Type: obj.TYPE_CONST, Offset: abi.FUNCDATA_LocalsPointerMaps}
	p.To = obj.Addr{Type: obj.TYPE_MEM, Name: obj.NAME_EXTERN, Sym: gd.Ctxt.Lookup("no_pointers_stackmap")}

	extern := func(sym *obj.LSym) obj.Addr { return obj.Addr{Type: obj.TYPE_ADDR, Name: obj.NAME_EXTERN, Sym: sym} }
	cfn := func() *obj.LSym { return gd.Ctxt.LookupABI(engine, obj.ABI0) }
	switch buildcfg.GOARCH {
	case "amd64":
		op(x86.ALEAQ, obj.Addr{Type: obj.TYPE_MEM, Name: obj.NAME_EXTERN, Sym: desc}, reg(x86.REG_AX))
		if indirect {
			op(x86.AMOVQ, obj.Addr{Type: obj.TYPE_MEM, Name: obj.NAME_PARAM, Reg: x86.REG_SP, Offset: int64(in[len(in)-1].FrameOffset(gd, abiInfo))}, reg(x86.REG_BX))
		} else {
			op(x86.ALEAQ, obj.Addr{Type: obj.TYPE_MEM, Name: obj.NAME_EXTERN, Sym: cfn()}, reg(x86.REG_BX))
		}
		op(x86.ALEAQ, obj.Addr{Type: obj.TYPE_MEM, Name: obj.NAME_PARAM, Reg: x86.REG_SP, Offset: 0}, reg(x86.REG_CX))
	case "arm64":
		op(arm64.AMOVD, extern(desc), reg(arm64.REG_R0))
		if indirect {
			op(arm64.AMOVD, obj.Addr{Type: obj.TYPE_MEM, Name: obj.NAME_PARAM, Reg: arm64.REGSP, Offset: int64(in[len(in)-1].FrameOffset(gd, abiInfo))}, reg(arm64.REG_R1))
		} else {
			op(arm64.AMOVD, extern(cfn()), reg(arm64.REG_R1))
		}
		op(arm64.AMOVD, obj.Addr{Type: obj.TYPE_ADDR, Name: obj.NAME_PARAM, Reg: arm64.REGSP, Offset: 0}, reg(arm64.REG_R2))
	}
	call := pp.Prog(gd, obj.ACALL)
	call.To = obj.Addr{Type: obj.TYPE_MEM, Name: obj.NAME_EXTERN, Sym: ir.Pkgs(gd).Runtime.Lookup("godotcall").LinksymABI(gd, obj.ABIInternal)}
	pp.Prog(gd, obj.ARET)
	pp.Flush(gd)
	return true
}
