// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"fmt"
	"internal/buildcfg"
	"regexp"
	"strings"
)

// Vectors: GCC's vector_size types of 16 bytes, and on them x86's
// intrinsics (headers_simd.go). A vector is a value of one of
// simd/archsimd's types (Float32x4), which internal/c23/simd has aliases
// of, and its operators and the intrinsics are that package's functions,
// small enough that the compiler makes an instruction of each. They are
// there only with GOEXPERIMENT=simd (doc/gd/cc.md, "SIMD").

// simdPkg is the package, under internal/c23, of vectors.
const simdPkg = "simd"

// hasVectors reports whether the target has vectors.
func hasVectors() bool {
	return buildcfg.Experiment.SIMD && buildcfg.GOARCH == "amd64"
}

func (t *ctype) isVector() bool { return t.kind == kVector }

// vectorOf is the vector of n elements of type t.
func vectorOf(t *ctype, n int64) *ctype { return &ctype{kind: kVector, elem: t, n: n} }

// withVector is t of GCC's vector_size: the vector of so many bytes.
func (p *parser) withVector(t *ctype, size int64, at pos) *ctype {
	if size == 0 {
		return t
	}
	if !hasVectors() {
		p.errorAt(at, "vector types need GOEXPERIMENT=simd and GOARCH=amd64")
	}
	e := t.unqual()
	if size != 16 || !e.isInteger() && e.kind != kFloat && e.kind != kDouble || e.kind == kBool || is128(e) || e.isBitInt() || e.isCap() {
		p.errorAt(at, "a vector of %d bytes of %s is not supported", size, t)
	}
	v := vectorOf(e, size/e.sizeof())
	v.q = t.q
	return v
}

// vecName is the name of the vector type t in internal/c23/simd.
func vecName(t *ctype) string {
	e := t.elem
	switch {
	case e.isFloat():
		return fmt.Sprintf("Float%dx%d", e.sizeof()*8, t.n)
	case e.isUnsigned():
		return fmt.Sprintf("Uint%dx%d", e.sizeof()*8, t.n)
	}
	return fmt.Sprintf("Int%dx%d", e.sizeof()*8, t.n)
}

// vecInt is the vector of signed integers that a comparison of vectors
// of type t is.
func vecInt(t *ctype) *ctype {
	e := tLLong
	switch t.elem.sizeof() {
	case 1:
		e = tSChar
	case 2:
		e = tShort
	case 4:
		e = tInt
	}
	return vectorOf(e, t.n)
}

// vecCall is a call of internal/c23/simd's function name, with a result
// of type t.
func vecCall(t *ctype, at pos, name string, args ...expr) expr {
	return &builtinCall{node{t.unqual(), at}, "vec:" + name, args}
}

// vecConvert converts e, of which one of e's type and t is a vector.
func (p *parser) vecConvert(e expr, t *ctype, at pos) expr {
	et := e.ty()
	switch {
	case et.isVector() && t.isVector() && vecName(et) == vecName(t):
		if compatible(et.unqual(), t.unqual()) {
			return e
		}
		return &cast{node{t.unqual(), at}, e}
	case et.isVector() && t.isVector():
		return vecCall(t, at, vecName(et)+"As"+vecName(t), e)
	case t.isVector():
		if c, ok := e.(*intConst); ok && c.v == 0 && c.t.isInteger() {
			return vecCall(t, at, vecName(t)+"Zero") // T()
		}
		if is128(et) {
			return vecCall(t, at, vecName(t)+"FromInt128", e)
		}
	case et.isVector() && is128(t):
		return vecCall(t, at, vecName(et)+"Int128", e)
	}
	p.errorAt(at, "cannot convert %s to %s", et, t)
	return nil
}

// vecOperands makes x and y, one of which is a vector, two vectors of
// one type: a scalar is every element.
func (p *parser) vecOperands(x, y expr, at pos, op string) (expr, expr, *ctype) {
	x, y = p.rvalue(x), p.rvalue(y)
	splat := func(e expr, t *ctype) expr {
		if !e.ty().isArith() {
			p.errorAt(at, "invalid operands to binary %s (have %s and %s)", op, x.ty(), y.ty())
		}
		return vecCall(t, at, vecName(t)+"Splat", p.convert(e, t.elem))
	}
	switch xt, yt := x.ty().unqual(), y.ty().unqual(); {
	case !xt.isVector():
		return splat(x, yt), y, yt
	case !yt.isVector():
		return x, splat(y, xt), xt
	case xt.elem.sizeof() != yt.elem.sizeof() || xt.elem.isFloat() != yt.elem.isFloat():
		p.errorAt(at, "invalid operands to binary %s (have %s and %s)", op, xt, yt)
		return nil, nil, nil
	default:
		return x, p.convert(y, xt), xt
	}
}

var vecOps = map[string]string{
	"+": "Add", "-": "Sub", "*": "Mul", "/": "Div", "%": "Rem", "&": "And", "|": "Or", "^": "Xor",
	"<<": "Shl", ">>": "Shr", "==": "Eq", "!=": "Ne", "<": "Lt", "<=": "Le", ">": "Gt", ">=": "Ge",
}

// vecBinop is x op y, of which one is a vector.
func (p *parser) vecBinop(at pos, op string, x, y expr) expr {
	name, ok := vecOps[op]
	x, y, t := p.vecOperands(x, y, at, op)
	if !ok || t.elem.isFloat() && (op == "%" || op == "&" || op == "|" || op == "^" || op == "<<" || op == ">>") {
		p.errorAt(at, "invalid operands to binary %s (have %s and %s)", op, x.ty(), y.ty())
	}
	rt := t
	switch op {
	case "==", "!=", "<", "<=", ">", ">=":
		rt = vecInt(t)
	}
	return vecCall(rt, at, vecName(t)+name, x, y)
}

// vecIndex is x[i], an element of the vector x: in memory, if x is.
func (p *parser) vecIndex(x, i expr, at pos) expr {
	t := x.ty()
	if !i.ty().isInteger() {
		p.errorAt(at, "array subscript is not an integer")
	}
	if isLvalue(x) {
		et := t.elem.qualified(t.q)
		ptr := &cast{node{ptrTo(et), at}, p.addressOf(x, at)}
		return p.derefOf(p.binop(at, "+", ptr, i), at)
	}
	return vecCall(t.elem, at, vecName(t)+"Get", x, p.convert(i, tUChar))
}

// vecBraced is the value of a vector of type t from a braced list of its
// elements, the { accepted.
func (p *parser) vecBraced(t *ctype, at pos) expr {
	var es []expr
	for !p.accept("}") {
		e := p.initExpr()
		if len(es) == 0 && e.ty().isVector() {
			e = p.assignConvert(p.rvalue(e), t, e.at(), "initializer")
			p.accept(",")
			p.expect("}")
			return e
		}
		if int64(len(es)) == t.n {
			p.errorAt(e.at(), "too many elements for %s", t)
		}
		es = append(es, p.assignConvert(p.rvalue(e), t.elem, e.at(), "initializer"))
		if !p.accept(",") {
			p.expect("}")
			break
		}
	}
	if len(es) == 0 {
		return vecCall(t, at, vecName(t)+"Zero")
	}
	for int64(len(es)) < t.n {
		es = append(es, p.convert(p.intc(0, tInt, at), t.elem))
	}
	return vecCall(t, at, vecName(t)+"Set", es...)
}

// vecCode is the Go of a call of internal/c23/simd's function name.
func (g *gen) vecCode(name string, e *builtinCall) string {
	s := libcAlias(simdPkg) + "." + name + "("
	for i, a := range e.args {
		if i > 0 {
			s += ", "
		}
		if k, ok := a.(*intConst); ok {
			s += constLit(k.t, k.v)
			continue
		}
		s += g.rv(a)
	}
	return s + ")"
}

// simdFunc matches the prototype of an intrinsic in a header: its name
// is internal/c23/simd's function's, with _mm's first letter M.
var simdFunc = regexp.MustCompile(`(?m)^[a-z_0-9 ]*\b_(mm_[a-z0-9_]+|rdtsc)\(`)

func init() {
	if !hasVectors() {
		return
	}
	for name, h := range simdHeaders {
		sysHeaders[name] = h
		for _, m := range simdFunc.FindAllStringSubmatch(h, -1) {
			libc["_"+m[1]] = simdPkg + ".M" + m[1][1:]
		}
	}
}

// simdMacros say which instructions there are intrinsics for. The
// program runs on a processor with AVX, but AVX's own intrinsics are not
// there.
const simdMacros = `
#define __SSE__ 1
#define __SSE2__ 1
#define __SSE3__ 1
#define __SSSE3__ 1
#define __SSE4_1__ 1
#define __SSE4_2__ 1
#define __POPCNT__ 1
#define __SSE_MATH__ 1
#define __SSE2_MATH__ 1
`

// simdLoads and simdStores are the intrinsics that load or store whole
// vectors, or (int64) the low half of one.
var (
	simdLoads = map[string]bool{
		"_mm_load_si128": true, "_mm_loadu_si128": true, "_mm_lddqu_si128": true, "_mm_stream_load_si128": true,
		"_mm_load_ps": true, "_mm_loadu_ps": true, "_mm_load_pd": true, "_mm_loadu_pd": true,
		"_mm_loadl_epi64": true, "_mm_loadu_si64": true,
	}
	simdStores = map[string]bool{
		"_mm_store_si128": true, "_mm_storeu_si128": true, "_mm_stream_si128": true,
		"_mm_store_ps": true, "_mm_storeu_ps": true, "_mm_stream_ps": true,
		"_mm_store_pd": true, "_mm_storeu_pd": true, "_mm_stream_pd": true,
		"_mm_storel_epi64": true, "_mm_storeu_si64": true,
	}
	simdHalf = map[string]bool{"_mm_loadl_epi64": true, "_mm_loadu_si64": true, "_mm_storel_epi64": true, "_mm_storeu_si64": true}
)

// simdMem is e, or if that is a call of one of simdLoads and simdStores
// the load or the store itself, at the pointer that the program cast to
// the intrinsic's type: the cast is of what is loaded or stored there
// and nothing else, so it is checked for that, where the pointer passed
// to a function would be checked for all that could be done through it.
// (And _mm_loadl_epi64 loads 8 bytes through a pointer to 16.)
func (p *parser) simdMem(e expr) expr {
	c, ok := e.(*call)
	if !ok || !hasVectors() || len(c.args) == 0 {
		return e
	}
	fn := c.fn
	if d, ok := fn.(*decay); ok {
		fn = d.x
	}
	v, ok := fn.(*varRef)
	if !ok || v.sym.kind != symFunc || !inSimdHeader(v.sym) {
		return e
	}
	name := v.sym.name
	if p.cxx && v.sym.src != "" {
		name = v.sym.src
	}
	load, store := simdLoads[name], simdStores[name]
	if !load && !store {
		return e
	}
	t := c.t
	if store {
		t = c.args[1].ty().unqual()
	}
	at := c.p
	mt := t
	if simdHalf[name] {
		mt = tLLong
	}
	ptr := c.args[0]
	for {
		k, ok := ptr.(*cast)
		if !ok || !k.x.ty().isPtr() || k.x.ty().isRef() || k.x.ty().elem.kind == kFunc {
			break
		}
		ptr = k.x
	}
	if pt := ptr.ty(); !sameType(pt.elem.unqual(), mt) {
		ptr = &cast{node{ptrTo(mt), at}, ptr}
	}
	var m expr = &deref{node{mt, at}, ptr}
	switch {
	case load && mt != t:
		return vecCall(t, at, "Mm_cvtsi64_si128", m)
	case load:
		return m
	case mt != t:
		return &cast{node{tVoid, at}, &assign{node{mt, at}, "=", m, vecCall(mt, at, "Mm_cvtsi128_si64", c.args[1]), mt}}
	}
	return &cast{node{tVoid, at}, &assign{node{mt, at}, "=", m, c.args[1], mt}}
}

// inSimdHeader reports whether s is declared in a header of intrinsics.
func inSimdHeader(s *symbol) bool {
	n, ok := strings.CutPrefix(s.p.file, "<")
	return ok && simdHeaders[strings.TrimSuffix(n, ">")] != ""
}

// useFunc notes that s, of C, is used: a function of a header of
// intrinsics that only others of those use is not.
func (p *parser) useFunc(s *symbol) {
	if s.used {
		return
	}
	if p.fn != nil && p.fn.sym != nil && inSimdHeader(p.fn.sym) && !p.fn.sym.used {
		p.fn.sym.uses = append(p.fn.sym.uses, s)
		return
	}
	s.used = true
	for _, u := range s.uses {
		p.useFunc(u)
	}
}
