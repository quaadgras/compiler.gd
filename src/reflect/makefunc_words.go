// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package reflect

import (
	"internal/abi"
	"internal/goarch"
	"runtime"
	"unsafe"
)

// A function that makeFuncWords made is called with its arguments as
// they were passed, not as Values: an integer, a bool or a float is
// its bits in a word, a pointer is itself. It is what internal/c23
// makes of a function of native code, which is given just those: a call
// of one makes no Value, and allocates nothing.

// maxWordArgs is the most parameters of a function that makeFuncWords
// makes.
const maxWordArgs = 16

// A wordStep is where a parameter or a result is, and what its word is.
type wordStep struct {
	kind   abiStepKind
	size   uint8
	signed bool // an integer that is extended with its sign
	bool   bool
	float  bool
	reg    int
	stkOff uintptr
}

type wordPlan struct {
	args   []wordStep
	ret    wordStep
	hasRet bool
}

// wordStepOf returns the step of a value of type t that steps pass, if
// it is one that is a word.
func wordStepOf(t *abi.Type, steps []abiStep) (wordStep, bool) {
	if len(steps) != 1 {
		return wordStep{}, false
	}
	st := steps[0]
	ws := wordStep{kind: st.kind, size: uint8(t.Size()), stkOff: st.stkOff}
	switch t.Kind() {
	case abi.Int, abi.Int8, abi.Int16, abi.Int32, abi.Int64:
		ws.signed = true
	case abi.Uint, abi.Uint8, abi.Uint16, abi.Uint32, abi.Uint64, abi.Uintptr:
	case abi.Bool:
		ws.bool = true
	case abi.Float32, abi.Float64:
		ws.float = true
	case abi.Pointer, abi.UnsafePointer:
	default:
		return wordStep{}, false
	}
	pointer := t.Kind() == abi.Pointer || t.Kind() == abi.UnsafePointer
	switch st.kind {
	case abiStepStack:
		if pointer {
			// (Marked by the kind of a pointer in a register, and
			// by its place in the frame.)
			ws.kind = abiStepPointer
			ws.reg = -1
		}
	case abiStepIntReg:
		if pointer || ws.float {
			return wordStep{}, false
		}
		ws.reg = st.ireg
	case abiStepPointer:
		if !pointer {
			return wordStep{}, false
		}
		ws.reg = st.ireg
	case abiStepFloatReg:
		if !ws.float {
			return wordStep{}, false
		}
		ws.reg = st.freg
	default:
		return wordStep{}, false
	}
	return ws, true
}

// makeFuncWords returns a function of type typ that calls fn with its
// arguments, the i'th in w[i] or, if it is a pointer, in p[i], and
// returns the word that fn returns as its result. It reports false if
// typ is not a function whose parameters and result are such: then
// MakeFunc makes one.
//
// The parameters that the compiler added (FuncType.NumOutBufs) are not
// among those that fn is given.
//
//go:linkname makeFuncWords
func makeFuncWords(typ Type, fn func(w [maxWordArgs]uint64, p [maxWordArgs]unsafe.Pointer) uint64) (Value, bool) {
	t := typ.common()
	if t.Kind() != abi.Func || wasmGCMode || goarch.BigEndian {
		return Value{}, false
	}
	ftyp := (*funcType)(unsafe.Pointer(t))
	if ftyp.IsVariadic() || ftyp.NumOut() > 1 {
		return Value{}, false
	}
	_, _, abid := funcLayout(ftyp, nil)
	plan := new(wordPlan)
	skip, nskip := ftyp.OutBufStart(), ftyp.NumOutBufs()
	for i, pt := range ftyp.InSlice() {
		if nskip > 0 && i >= skip && i < skip+nskip {
			continue
		}
		if pt.Size() == 0 {
			return Value{}, false
		}
		ws, ok := wordStepOf(pt, abid.call.stepsForValue(i))
		if !ok {
			return Value{}, false
		}
		plan.args = append(plan.args, ws)
	}
	if len(plan.args) > maxWordArgs {
		return Value{}, false
	}
	if ftyp.NumOut() == 1 {
		rt := ftyp.Out(0)
		if rt.Size() == 0 {
			return Value{}, false
		}
		ws, ok := wordStepOf(rt, abid.ret.stepsForValue(0))
		if !ok {
			return Value{}, false
		}
		plan.ret, plan.hasRet = ws, true
	}
	impl := &makeFuncImpl{
		makeFuncCtxt: makeFuncCtxt{
			fn:      abi.FuncPCABI0(makeFuncStub),
			escMask: allEscapeMask,
			stack:   abid.stackPtrs,
			argLen:  abid.stackCallArgsSize,
			regPtrs: abid.inRegPtrs,
		},
		ftyp:  ftyp,
		words: fn,
		wplan: plan,
	}
	publicationBarrier()
	return Value{typ_: t, ptr: unsafe.Pointer(impl), flag: flag(Func)}, true
}

// wordOf returns the word of a value that is the low bytes of v.
func (st *wordStep) wordOf(v uint64) uint64 {
	switch {
	case st.bool:
		if v&0xff != 0 {
			return 1
		}
		return 0
	case st.size >= 8:
		return v
	case st.signed:
		sh := 64 - 8*uint(st.size)
		return uint64(int64(v<<sh) >> sh)
	}
	return v & (1<<(8*uint(st.size)) - 1)
}

// callWords is callReflect for a function that makeFuncWords made.
func callWords(ctxt *makeFuncImpl, frame unsafe.Pointer, retValid *bool, regs *abi.RegArgs) {
	plan := ctxt.wplan
	var w [maxWordArgs]uint64
	var p [maxWordArgs]unsafe.Pointer
	for i := range plan.args {
		st := &plan.args[i]
		switch st.kind {
		case abiStepPointer:
			if st.reg < 0 {
				p[i] = *(*unsafe.Pointer)(add(frame, st.stkOff, "pointer in the frame"))
			} else {
				p[i] = regs.Ptrs[st.reg]
			}
		case abiStepIntReg:
			w[i] = st.wordOf(uint64(regs.Ints[st.reg]))
		case abiStepFloatReg:
			if st.size == 4 {
				f := archFloat32FromReg(regs.Floats[st.reg])
				w[i] = uint64(*(*uint32)(unsafe.Pointer(&f)))
			} else {
				w[i] = regs.Floats[st.reg]
			}
		case abiStepStack:
			var v uint64
			memmove(unsafe.Pointer(&v), add(frame, st.stkOff, "word in the frame"), uintptr(st.size))
			if st.float {
				w[i] = v
			} else {
				w[i] = st.wordOf(v)
			}
		}
	}
	r := ctxt.words(w, p)
	if plan.hasRet {
		st := &plan.ret
		if st.bool {
			r = st.wordOf(r)
		}
		switch st.kind {
		case abiStepIntReg, abiStepPointer:
			if st.reg < 0 {
				*(*uintptr)(add(frame, st.stkOff, "pointer in the frame")) = uintptr(r)
			} else {
				// (As callReflect: a pointer is in Ints on the
				// way back.)
				regs.Ints[st.reg] = uintptr(r)
			}
		case abiStepFloatReg:
			if st.size == 4 {
				b := uint32(r)
				regs.Floats[st.reg] = archFloat32ToReg(*(*float32)(unsafe.Pointer(&b)))
			} else {
				regs.Floats[st.reg] = r
			}
		case abiStepStack:
			memmove(add(frame, st.stkOff, "word in the frame"), unsafe.Pointer(&r), uintptr(st.size))
		}
	}
	*retValid = true
	runtime.KeepAlive(ctxt)
}
