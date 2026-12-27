// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Expressions. rv returns a Go expression of a C value (goType of its
// type; a struct's is the *c23.Void to it), emitting first the statements
// it needs. Where C leaves the order unspecified, those statements may
// run before the operands they are beside.

// An lval is a C lvalue: a Go variable, or memory at a *c23.Void.
type lval struct {
	goVar string
	addr  string
	t     *ctype
	f     *field // a bit-field
	// The Go expression of the value, if the object is known statically:
	// Go's own typed access, safe without c23's checks.
	direct string
	// In the 1:1 translation (thin.go) an lvalue is this, an addressable
	// Go expression, and addr its address, a Go pointer.
	x string
	// ubase is the union that the lvalue is a member of, if the member
	// is a pointer where the union has an integer too, or that integer
	// (unionPtrPun).
	ubase string
}

func (g *gen) lv(e expr) lval {
	return g.tlv(e, false)

}

func (g *gen) globalName(s *symbol) string {
	if def := g.ext[s.name]; s.linkage == 'e' && def != nil {
		s = def
	}
	n, ok := g.names[s]
	if !ok {
		g.errorf(s.p, "internal error: no name for %s", s.name)
	}
	if s.kind == symVar && !s.t.isComplete() && !(g.o.unit != "" && s.t.kind == kArray) {
		g.errorf(s.p, "undefined reference to %q", s.name)
	}
	if _, lib := libcVars[s.name]; s.kind == symVar && s.storage == sExtern && !s.defined && !lib && !g.o.undef && g.o.unit == "" {
		g.errorf(s.p, "undefined reference to %q", s.name)
	}
	return n
}

// compound initializes a compound literal where it is evaluated: its
// object's *c23.Void.
func (g *gen) compound(e *compoundLit) string {
	return taddr(g.tcompound(e))

}

// bind makes l's address a temporary, so that it is evaluated once.
func (g *gen) bind(l *lval) {
	if l.x != "" {
		g.tbind(l)
		return
	}
	if l.goVar != "" || isSimple(l.addr) {
		return
	}
	t := g.tmp("*c23.Void")
	g.p("%s = %s", t, l.addr)
	l.addr = t
}

func isSimple(s string) bool {
	for _, c := range s {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func (g *gen) load(l lval) string {
	if l.x != "" {
		return g.tload(l)
	}
	if l.goVar != "" {
		return l.goVar
	}
	if l.direct != "" && directScalar(l.t) && l.f == nil {
		return l.direct
	}
	if l.f != nil {
		return g.bitLoad(l.addr, l.f)
	}
	if isAtomic(l) {
		return g.fromOld(atomicLoad(l.addr, l.t), l.t)
	}
	if isAtomicAgg(l) {
		// An _Atomic struct: copied whole, under its lock.
		t := g.cellTmp(l.t.unqual())
		g.p("c23.AtomicLoadAgg(%s, %s, %d)", t, l.addr, l.t.sizeof())
		return t
	}
	return loadCode(l.addr, l.t)
}

// isAtomicAgg reports whether l is an _Atomic struct in memory, which
// internal/c23 copies under a lock.
func isAtomicAgg(l lval) bool {
	return l.t.q&qAtomic != 0 && l.goVar == "" && l.f == nil && l.t.kind == kStruct
}

// isAtomic reports whether l is an _Atomic object in memory.
func isAtomic(l lval) bool {
	return l.t.q&qAtomic != 0 && l.goVar == "" && l.f == nil && l.t.isScalar()
}

func atomicLoad(addr string, t *ctype) string {
	if goType(t) == "*c23.Void" {
		return fmt.Sprintf("c23.AtomicLoad%s(%s)", atomicWord(t), addr)
	}
	if n := atomicBits(t); n != 0 {
		return fmt.Sprintf("c23.AtomicLoad%d[%s](%s)", n, goType(t), addr)
	}
	return fmt.Sprintf("c23.AtomicLoad[%s](%s)", goType(t), addr)
}

// atomicWord is what the names of internal/c23's atomic operations on a
// word that holds a pointer end in: C for an intptr_t or a uintptr_t,
// whose word says whether it is a pointer, and P for a pointer.
func atomicWord(t *ctype) string {
	if t.isCap() {
		return "C"
	}
	return "P"
}

// atomicBits is 32 or 64 for an integer type of 4 or 8 bytes, whose
// atomic operations are internal/c23's small ones of that size, and 0
// for any other type.
func atomicBits(t *ctype) int {
	if !t.isInteger() || t.kind == kBool || t.isBitInt() || is128(t) || t.isCap() {
		return 0
	}
	switch t.sizeof() {
	case 4:
		return 32
	case 8:
		return 64
	}
	return 0
}

func atomicCAS(addr string, t *ctype, old, new string) string {
	if goType(t) == "*c23.Void" {
		return fmt.Sprintf("c23.AtomicCAS%s(%s, %s, %s)", atomicWord(t), addr, old, new)
	}
	if n := atomicBits(t); n != 0 {
		return fmt.Sprintf("c23.AtomicCAS%d(%s, %s(%s), %s(%s))", n, addr, goType(t), old, goType(t), new)
	}
	return fmt.Sprintf("c23.AtomicCAS(%s, %s, %s)", addr, old, new)
}

// atomicUpdate replaces the _Atomic object l's value v with next(v),
// atomically: the old and new values' temporaries.
func (g *gen) atomicUpdate(l lval, next func(cur string) string) (string, string) {
	t := goType(l.t)
	old, new := g.tmp(t), g.tmp(t)
	g.p("for {")
	g.p("%s = %s", old, atomicLoad(l.addr, l.t))
	g.p("%s = %s", new, next(old))
	g.p("if %s { break }", atomicCAS(l.addr, l.t, old, new))
	g.p("}")
	return old, new
}

func loadCode(addr string, t *ctype) string {
	switch t.kind {
	case kBool, kUChar:
		return fmt.Sprintf("c23.Peek8(%s)", addr)
	case kChar, kSChar:
		return fmt.Sprintf("int8(c23.Peek8(%s))", addr)
	case kShort:
		return fmt.Sprintf("int16(c23.Peek16(%s))", addr)
	case kUShort:
		return fmt.Sprintf("c23.Peek16(%s)", addr)
	case kInt:
		return fmt.Sprintf("int32(c23.Peek32(%s))", addr)
	case kUInt:
		return fmt.Sprintf("c23.Peek32(%s)", addr)
	case kLong, kLLong:
		return fmt.Sprintf("%s(c23.Peek%d(%s))", goType(t), t.sizeof()*8, addr)
	case kULong, kULLong:
		return fmt.Sprintf("c23.Peek%d(%s)", t.sizeof()*8, addr)
	case kFloat:
		return fmt.Sprintf("c23.PeekF32(%s)", addr)
	case kDouble, kLDouble:
		return fmt.Sprintf("c23.PeekF64(%s)", addr)
	case kIntCap, kUIntCap:
		return fmt.Sprintf("c23.PeekCap(%s)", addr)
	case kPtr, kNullptr, kVaList:
		return fmt.Sprintf("c23.PeekPtr(%s)", addr)
	case kStruct, kArray:
		return addr
	case kInt128:
		return fmt.Sprintf("c23.LoadI128(%s)", addr)
	case kUInt128:
		return fmt.Sprintf("c23.LoadU128(%s)", addr)
	case kComplex:
		switch t.elem.kind {
		case kFloat:
			return fmt.Sprintf("c23.LoadC64(%s)", addr)
		case kLDouble:
			return fmt.Sprintf("c23.LoadCL(%s)", addr)
		}
		return fmt.Sprintf("c23.LoadC128(%s)", addr)
	}
	panic(fmt.Sprintf("load of %s", t))
}

// bitsOf is v, a Go expression of t's Go type, as an unsigned integer of
// n bits; c is v's node, if a constant.
func bitsOf(n int, t *ctype, v string, c expr) string {
	if k, ok := c.(*intConst); ok {
		return fmt.Sprintf("uint%d(%d)", n, uint64(k.v)&(^uint64(0)>>(64-n)))
	}
	return fmt.Sprintf("uint%d(%s)", n, v)
}

// store stores v, of type t, at addr; c is v's node, for constants.
func (g *gen) store(addr string, t *ctype, v string, c expr) {
	switch t.kind {
	case kBool, kChar, kSChar, kUChar:
		g.p("c23.Poke8(%s, %s)", addr, bitsOf(8, t, v, c))
	case kShort, kUShort:
		g.p("c23.Poke16(%s, %s)", addr, bitsOf(16, t, v, c))
	case kInt, kUInt:
		g.p("c23.Poke32(%s, %s)", addr, bitsOf(32, t, v, c))
	case kLong, kULong, kLLong, kULLong:
		g.p("c23.Poke%d(%s, %s)", t.sizeof()*8, addr, bitsOf(int(t.sizeof()*8), t, v, c))
	case kFloat:
		g.p("c23.PokeF32(%s, %s)", addr, v)
	case kDouble, kLDouble:
		g.p("c23.PokeF64(%s, %s)", addr, v)
	case kIntCap, kUIntCap:
		g.p("c23.PokeCap(%s, %s)", addr, v)
	case kPtr, kNullptr, kVaList:
		g.p("c23.PokePtr(%s, %s)", addr, v)
	case kStruct, kArray:
		g.p("%s", moveCode(addr, v, t))
	case kInt128:
		g.p("c23.StoreI128(%s, %s)", addr, v)
	case kUInt128:
		g.p("c23.StoreU128(%s, %s)", addr, v)
	case kComplex:
		switch t.elem.kind {
		case kFloat:
			g.p("c23.StoreC64(%s, %s)", addr, v)
		case kLDouble:
			g.p("c23.StoreCL(%s, %s)", addr, v)
		default:
			g.p("c23.StoreC128(%s, %s)", addr, v)
		}
	default:
		panic(fmt.Sprintf("store of %s", t))
	}
}

func (g *gen) storeL(l lval, v string, c expr) {
	switch {
	case l.x != "":
		g.tstore(l, v, c)
	case l.goVar != "":
		g.p("%s = %s", l.goVar, v)
	case l.direct != "" && directScalar(l.t) && l.f == nil:
		if k, ok := c.(*intConst); ok {
			v = constLit(l.t, k.v)
		}
		g.p("%s = %s", l.direct, v)
	case l.f != nil:
		g.bitStore(l.addr, l.f, v, c)
	case isAtomicAgg(l):
		g.p("c23.AtomicStoreAgg(%s, %s, %d)", l.addr, g.toOld(v, l.t), l.t.sizeof())
	case isAtomic(l):
		if goType(l.t) == "*c23.Void" {
			g.p("c23.AtomicStore%s(%s, %s)", atomicWord(l.t), l.addr, g.toOld(v, l.t))
		} else {
			if k, ok := c.(*intConst); ok {
				v = constLit(l.t, k.v)
			}
			if n := atomicBits(l.t); n != 0 {
				g.p("c23.AtomicStore%d(%s, %s(%s))", n, l.addr, goType(l.t), v)
			} else {
				g.p("c23.AtomicStore(%s, %s(%s))", l.addr, goType(l.t), v)
			}
		}
	default:
		g.store(l.addr, l.t, v, c)
	}
}

// Bit-fields: in a unit of their type's size at the field's offset.

func (g *gen) bitLoad(addr string, f *field) string {
	n := int(f.unit.sizeof() * 8)
	raw := fmt.Sprintf("c23.Peek%d(%s)", n, addr)
	if f.ubytes > 0 {
		n = 64
		raw = fmt.Sprintf("c23.LoadBytes(%s, %d)", addr, f.ubytes)
	}
	t := f.t
	if t.isUnsigned() {
		v := fmt.Sprintf("((%s >> %d) & %d)", raw, f.bitAt, uint64(1)<<f.bits-1)
		if f.bits == 64 {
			v = raw
		}
		return fmt.Sprintf("%s(%s)", goType(t), v)
	}
	// Signed: shift it to the top, then back down with its sign.
	return fmt.Sprintf("%s(int%d(%s << %d) >> %d)", goType(t), n, raw, n-f.bitAt-f.bits, n-f.bits)
}

func (g *gen) bitStore(addr string, f *field, v string, c expr) {
	n := int(f.unit.sizeof() * 8)
	if f.ubytes > 0 {
		n = 64
	}
	if !isSimple(addr) {
		t := g.tmp("*c23.Void")
		g.p("%s = %s", t, addr)
		addr = t
	}
	mask := (uint64(1)<<f.bits - 1) << f.bitAt
	if f.bits == 64 {
		mask = ^uint64(0)
	}
	m := mask
	if n < 64 {
		m &= uint64(1)<<n - 1
	}
	load, store := fmt.Sprintf("c23.Peek%d(%s)", n, addr), fmt.Sprintf("c23.Poke%d(%s, ", n, addr)
	if f.ubytes > 0 {
		load, store = fmt.Sprintf("c23.LoadBytes(%s, %d)", addr, f.ubytes), fmt.Sprintf("c23.StoreBytes(%s, %d, ", addr, f.ubytes)
	}
	if k, ok := c.(*intConst); ok {
		g.p("%s%s&^%d | %d)", store, load, m, (uint64(k.v)<<f.bitAt)&m)
		return
	}
	g.p("%s%s&^%d | (%s<<%d)&%d)", store, load, m, bitsOf(n, f.t, v, c), f.bitAt, m)
}

// effect evaluates e for its effects.
func (g *gen) effect(e expr) {
	switch e := e.(type) {
	case *assign:
		g.assign(e, false)
	case *incDec:
		g.incDec(e, false)
	case *binary:
		switch e.op {
		case ",":
			g.effect(e.x)
			g.effect(e.y)
			return
		case "&&", "||":
			c := g.cond(e.x)
			if e.op == "||" {
				c = "!(" + c + ")"
			}
			g.p("if %s {", c)
			g.effect(e.y)
			g.p("}")
			return
		}
		g.effect(e.x)
		g.effect(e.y)
	case *cond:
		c := g.cond(e.c)
		g.p("if %s {", c)
		g.effect(e.x)
		g.p("} else {")
		g.effect(e.y)
		g.p("}")
	case *call:
		if g.smallCopy(e) {
			return
		}
		v := g.fenvCall(e, g.callCode(e))
		if strings.HasPrefix(v, "t") && isSimple(v) || g.u.callInto[e] != nil {
			return
		}
		if e.t.kind != kVoid && e.t.kind != kStruct {
			g.p("_ = %s", v)
		} else if v != "" && !(e.t.kind == kStruct) {
			g.p("%s", v)
		}
	case *cast:
		g.effect(e.x)
	case *intConst, *floatConst, *strLit, *varRef:
	case *stmtExpr:
		g.stmtExprCode(e, false)
	case *vaOp:
		if v := g.vaOp(e); v != "" {
			g.p("_ = %s", v) // va_arg moves ap on
		}
	case *builtinCall:
		if v := g.builtinCode(e); v != "" && isSimple(v) {
			g.p("_ = %s", v)
		} else if v != "" {
			g.p("%s", v)
		}
	case *unary:
		g.effect(e.x)
	case *decay:
		g.effect(e.x)
	case *addrOf:
		if _, ok := e.x.(*compoundLit); ok {
			g.rv(e)
		}
		g.effect(e.x)
	case *member:
		g.effect(e.x)
	case *deref:
		v := g.rv(e)
		if e.t.kind != kStruct && e.t.kind != kArray {
			g.p("_ = %s", v)
		} else if e.t.kind == kStruct && !isSimple(v) && !isPure(v) {
			// Not loaded, but its address is computed: a call's
			// result (C++: a reference).
			g.p("_ = %s", v)
		}
	case *compoundLit:
		g.compound(e)
	case *seqExpr:
		for _, s := range e.pre {
			g.stmt(s)
		}
		g.effect(e.x)
	default:
		v := g.rv(e)
		if !isSimple(v) {
			g.p("_ = %s", v)
		}
	}
}

// cond returns e, a scalar, as a Go bool.
func (g *gen) cond(e expr) string {
	switch e := e.(type) {
	case *binary:
		switch e.op {
		case "&&", "||":
			x := g.cond(e.x)
			var y string
			pre := g.capture(func() { y = g.cond(e.y) })
			if pre == "" {
				return fmt.Sprintf("(%s %s %s)", x, e.op, y)
			}
			t := g.tmp("bool")
			g.p("%s = %s", t, x)
			if e.op == "&&" {
				g.p("if %s {", t)
			} else {
				g.p("if !%s {", t)
			}
			g.out.WriteString(pre)
			g.p("%s = %s", t, y)
			g.p("}")
			return t
		case "==", "!=", "<", ">", "<=", ">=":
			return g.compare(e)
		}
	case *unary:
		if e.op == "!" {
			return "!(" + g.cond(e.x) + ")"
		}
	case *intConst:
		if e.v != 0 {
			return "true"
		}
		return "false"
	}
	v := g.rv(e)
	t := e.ty()
	if t.isPtr() || t.kind == kNullptr {
		return fmt.Sprintf("(%s != nil)", v)
	}
	if t.isPtr() || t.kind == kNullptr || t.kind == kVaList || t.isCap() {
		return fmt.Sprintf("(c23.Addr(%s) != 0)", v)
	}
	if is128(t) {
		return fmt.Sprintf("!%s.IsZero()", v)
	}
	return fmt.Sprintf("(%s != 0)", v)
}

func (g *gen) compare(e *binary) string {
	if e.x.ty().isPtr() || e.x.ty().kind == kNullptr || e.y.ty().isPtr() || e.y.ty().kind == kNullptr {
		return g.tcompare(e)
	}
	x, y := g.rv(e.x), g.rv(e.y)
	if is128(e.x.ty()) {
		return fmt.Sprintf("(%s.Cmp(%s) %s 0)", x, y, e.op)
	}
	if e.x.ty().isPtr() || e.x.ty().kind == kNullptr {
		return fmt.Sprintf("(%s %s %s)", g.addrCode(e.x, x), e.op, g.addrCode(e.y, y))
	}
	if s, ok := g.fenvOf(e); ok {
		if code := fenvCompare(e.op, x, y, e.x.ty(), s); code != "" {
			return code
		}
	}
	if t := e.x.ty(); t.isCap() {
		return fmt.Sprintf("(%s %s %s)", capValue(x, t), e.op, capValue(y, t))
	}
	return fmt.Sprintf("(%s %s %s)", x, e.op, y)
}

// addrCode is a pointer's address, for comparisons.
func (g *gen) addrCode(e expr, v string) string {
	if c, ok := e.(*intConst); ok {
		return fmt.Sprintf("uintptr(%d)", uint64(c.v)&(1<<(8*target.ptrSize)-1))
	}
	return "c23.Addr(" + v + ")"
}

// rv returns e's value.
func (g *gen) rv(e expr) string {
	if v, ok := g.trv(e); ok {
		return v
	}

	switch e := e.(type) {
	case *intConst:
		return constLit(e.t, e.v)
	case *floatConst:
		return floatLit(e.t, e.v)
	case *complexConst:
		return fmt.Sprintf("%s(complex(%s, %s))", goType(e.t), floatLit(tDouble, e.re), floatLit(tDouble, e.im))
	case *strLit:
		return g.str(e)
	case *varRef:
		if e.sym.kind == symFunc {
			return g.funcPtr(e.sym)
		}
		return g.load(g.lv(e))
	case *deref, *member, *compoundLit:
		return g.load(g.lv(e))
	case *decay:
		if e.x.ty().kind == kFunc {
			if v, ok := e.x.(*varRef); ok {
				return g.funcPtr(v.sym)
			}
			return g.rv(e.x)
		}
		return g.lv(e.x).addr
	case *addrOf:
		if v, ok := e.x.(*varRef); ok && v.sym.kind == symFunc {
			return g.funcPtr(v.sym)
		}
		if isLvalue(e.x) {
			return g.lv(e.x).addr
		}
		return g.rv(e.x) // a struct value's memory
	case *unary:
		switch e.op {
		case "!":
			if e.t.kind == kBool {
				return "uint8(c23.B2I(" + g.cond(e) + "))" // C++
			}
			return "c23.B2I(" + g.cond(e) + ")"
		case "-":
			if is128(e.t) {
				return g.rv(e.x) + ".Neg()"
			}
			if e.t.isCap() {
				return "c23.CapUnary('-', " + g.rv(e.x) + ")"
			}
			return wrapBits("(-"+g.rv(e.x)+")", e.t)
		case "~":
			if is128(e.t) {
				return g.rv(e.x) + ".Not()"
			}
			if e.t.isCap() {
				return "c23.CapUnary('~', " + g.rv(e.x) + ")"
			}
			return wrapBits("(^"+g.rv(e.x)+")", e.t)
		}
	case *binary:
		return g.binary(e)
	case *assign:
		return g.assign(e, true)
	case *incDec:
		return g.incDec(e, true)
	case *cond:
		return g.condExpr(e)
	case *call:
		return g.fenvCall(e, g.callCode(e))
	case *cast:
		return g.castCode(e)
	case *stmtExpr:
		return g.stmtExprCode(e, true)
	case *vlaSizeof:
		return g.vlaSize(e.of)
	case *goVal:
		return e.code
	case *labelAddr:
		return fmt.Sprintf("c23.FromInt(%d)", e.l.id)
	case *seqExpr:
		for _, s := range e.pre {
			g.stmt(s)
		}
		return g.rv(e.x)
	case *vaOp:
		return g.vaOp(e)
	case *builtinCall:
		return g.builtinCode(e)
	}
	g.errorf(e.at(), "internal error: unexpected expression %T", e)
	return ""
}

func (g *gen) binary(e *binary) string {
	switch e.op {
	case ",":
		g.effect(e.x)
		return g.rv(e.y)
	case "&&", "||", "==", "!=", "<", ">", "<=", ">=":
		if e.t.kind == kBool {
			return "uint8(c23.B2I(" + g.cond(e) + "))" // C++
		}
		return "c23.B2I(" + g.cond(e) + ")"
	}
	xt := e.x.ty()
	if xt.isPtr() {
		if p, ok := g.telem(e); ok {
			return p
		}
		if e.y.ty().isPtr() {
			p := g.rvAddr(e.x)
			return g.tptrSub(p, g.rvAddr(e.y), xt, e.t)
		}
		p := g.rv(e.x)
		return g.ptrAdd(p, xt, e.y, e.op == "-")
	}
	x, y := g.rv(e.x), g.rv(e.y)
	if (e.op == "/" || e.op == "%" || e.op == "<<" || e.op == ">>") && isConstExpr(e.y) {
		// A constant Go would reject at compile time (division by zero,
		// a negative shift), which C rejects only if it runs.
		if c, ok := e.y.(*intConst); ok && (c.v == 0 && (e.op == "/" || e.op == "%") || c.v < 0) {
			y = "c23.Val(" + y + ")"
		}
		if c, ok := e.y.(*floatConst); ok && c.v == 0 {
			y = "c23.Val(" + y + ")"
		}
	}
	if is128(e.t) {
		return arith128(e.op, x, y)
	}
	if e.t.isCap() {
		return capArith(e.op, x, y, e.t)
	}
	if s, ok := g.fenvOf(e); ok {
		if code := fenvArith(e.op, x, y, e.t, s); code != "" {
			return code
		}
	}
	return wrapBits(fmt.Sprintf("(%s %s %s)", x, e.op, y), e.t)
}

// complexConvert converts to or from a complex type.
func complexConvert(x string, from, to *ctype) string {
	switch {
	case to.kind == kComplex && from.kind == kComplex:
		if goType(from) == goType(to) {
			return x
		}
		return fmt.Sprintf("%s(%s)", goType(to), x)
	case to.kind == kComplex:
		f := goType(to.elem)
		return fmt.Sprintf("complex(%s(%s), 0)", f, convertCode(x, from, to.elem))
	case to.kind == kBool:
		return fmt.Sprintf("c23.B2U8(%s != 0)", x)
	}
	// C takes the real part.
	return convertCode(fmt.Sprintf("real(%s)", x), from.elem, to)
}

// wrapBits wraps x, a Go value of t's Go type, to t's width if t is a
// _BitInt narrower than its Go type.
func wrapBits(x string, t *ctype) string {
	if !t.isBitInt() || t.n == t.sizeof()*8 {
		return x
	}
	w := t.sizeof() * 8
	if t.kind == kUBitInt {
		return fmt.Sprintf("(%s & %d)", x, uint64(1)<<t.n-1)
	}
	return fmt.Sprintf("(%s << %d >> %d)", x, w-t.n, w-t.n)
}

// elemSize is the size of what a pointer of type t points to.
func (g *gen) elemSize(t *ctype) int64 {
	if t.elem.kind == kVoid || t.elem.kind == kFunc {
		return 1
	}
	return t.elem.sizeof()
}

// ptrAdd is p plus or minus i elements.
func (g *gen) ptrAdd(p string, pt *ctype, i expr, neg bool) string {
	return g.tptrAdd(p, pt, i, neg)

}

func (g *gen) castCode(e *cast) string {
	to := e.t
	from := e.x.ty()
	if to.kind == kVoid {
		g.effect(e.x)
		return ""
	}
	if to.isPtr() {
		if c, ok := e.x.(*call); ok {
			if code, ok := g.allocCall(c, to); ok {
				return code
			}
		}
	}
	x := g.rv(e.x)
	if s, ok := g.fenvOf(e); ok {
		return convertUnder(x, from, to, s)
	}
	return convertCode(x, from, to)
}

// convertCode converts the Go value x of C type from to C type to.
// constConv matches an integer constant as constLit writes it: its type
// and its value.
var constConv = regexp.MustCompile(`^(c23\.(?:Bool|Char|SChar|UChar|Short|UShort|Int|UInt|Long|ULong|LongLong|ULongLong|Wchar|Char16|Char32)|u?int(?:8|16|32|64))\((-?[0-9]+)\)$`)

func convertCode(x string, from, to *ctype) string {
	if to.isVector() && from.isVector() {
		return x // of one Go type: vecConvert
	}
	if is128(to) && from.isCap() {
		x, from = fmt.Sprintf("%s(%s)", goType(capInt(from)), capValue(x, from)), capInt(from)
	}
	if is128(from) && to.isCap() {
		return convertCode(convertCode(x, from, capInt(to)), capInt(to), to)
	}
	if is128(to) || is128(from) {
		if m := constConv.FindStringSubmatch(x); m != nil && is128(to) {
			return constLitStr(to, m[2])
		}
		return convert128(x, from, to)
	}
	if to.kind == kComplex || from.kind == kComplex {
		return complexConvert(x, from, to)
	}
	if m := constConv.FindStringSubmatch(x); m != nil && to.isInteger() && !to.isBitInt() {
		// A constant: converted here, as Go would reject an overflow.
		if v, err := strconv.ParseInt(m[2], 10, 64); err == nil {
			return constLit(to, v)
		}
		if v, err := strconv.ParseUint(m[2], 10, 64); err == nil {
			return constLit(to, int64(v))
		}
	}
	fromPtr := from.isPtr() || from.kind == kNullptr || from.kind == kVaList || from.isCap()
	switch {
	case to.kind == kBool:
		if fromPtr {
			return fmt.Sprintf("c23.B2U8(c23.Addr(%s) != 0)", x)
		}
		return fmt.Sprintf("c23.B2U8(%s != 0)", x)
	case to.isCap():
		// A pointer is one still; an integer is its low 63 bits
		// (internal/c23's intcap.go).
		switch {
		case from.isCap():
			return x
		case fromPtr:
			return fmt.Sprintf("c23.PtrToCap(%s)", x)
		case from.isUnsigned() || from.isFloat() && to.kind == kUIntCap:
			return fmt.Sprintf("c23.UintToCap(uint64(%s))", x)
		}
		return fmt.Sprintf("c23.IntToCap(int64(%s))", x)
	case to.isInteger():
		if from.isCap() {
			return wrapBits(fmt.Sprintf("%s(%s)", goType(to), capValue(x, from)), to)
		}
		if fromPtr {
			return wrapBits(fmt.Sprintf("%s(c23.Addr(%s))", goType(to), x), to)
		}
		if goType(from) == goType(to) {
			if to.isBitInt() && !(from.isBitInt() && from.n <= to.n && from.isUnsigned() == to.isUnsigned()) {
				return wrapBits(x, to)
			}
			return x
		}
		if from.isFloat() || to.isBitInt() {
			return wrapBits(fmt.Sprintf("%s(%s)", goType(to), x), to)
		}
		return fmt.Sprintf("%s(%s)", goType(to), x)
	case to.isFloat():
		if from.isCap() {
			return fmt.Sprintf("%s(%s)", goType(to), capValue(x, from))
		}
		if goType(from) == goType(to) {
			return x
		}
		return fmt.Sprintf("%s(%s)", goType(to), x)
	case to.isPtr() || to.kind == kNullptr || to.kind == kVaList:
		if from.isCap() {
			return fmt.Sprintf("c23.CapToPtr(%s)", x)
		}
		if fromPtr {
			return x
		}
		return fmt.Sprintf("c23.IntPtr(uintptr(%s))", x)
	case to.kind == kStruct:
		return x
	}
	panic(fmt.Sprintf("conversion of %s to %s", from, to))
}

// inUnion reports whether l is in a member of a union that is in a value
// of its own (types.go's unionPtr), which is another when another member
// of the union is used.
func inUnion(l lval) bool {
	return strings.Contains(l.x, "c23.UnionBox[") || strings.Contains(l.addr, "c23.UnionBox[")
}

// unionSet is x, the Go of an lvalue that is stored whole next, with
// what the union held left alone if it is a member of one (internal/c23's
// UnionSet).
func unionSet(x string) string {
	const box = "(*c23.UnionBox["
	if strings.HasPrefix(x, box) && strings.HasSuffix(x, ")") && balanced(x[1:len(x)-1]) {
		return "(*c23.UnionSet[" + x[len(box):]
	}
	return x
}

func (g *gen) assign(e *assign, value bool) string {
	t := e.x.ty()
	if t.kind == kStruct {
		l := g.lv(e.x)
		if inUnion(l) {
			// (Below.)
			src := g.tmp("*" + g.mirror(t))
			g.p("%s = %s", src, g.rv(e.y))
			l.x = unionSet(l.x)
			g.bind(&l)
			g.tstore(l, src, nil)
			return l.addr
		}
		g.bind(&l)
		src := g.rv(e.y)

		g.tstore(l, src, nil)
		return l.addr

	}
	l := g.lv(e.x)
	if isAtomic(l) && e.op != "=" {
		// x op= y: atomically.
		g.bind(&l)
		op := e.op[:len(e.op)-1]
		y := g.tmp(g.gt(e.y.ty()))
		g.p("%s = %s", y, g.rv(e.y))
		_, new := g.atomicUpdate(l, func(cur string) string {
			if t.isPtr() {
				return g.ptrAdd(cur, t, &goVal{node{e.y.ty(), e.p}, y}, op == "-")
			}
			x := convertCode(cur, t.unqual(), e.ct)
			if e.ct.isCap() {
				return convertCode(capArith(op, x, y, e.ct), e.ct, t.unqual())
			}
			return convertCode(fmt.Sprintf("(%s %s %s)", x, op, y), e.ct, t.unqual())
		})
		return new
	}
	var v string
	y := e.y
	if (inUnion(l) || l.goVar == "" && !simpleLvalue(l.x)) && (e.op != "=" || !isConstExpr(y)) {
		// The value is made before the member is asked for: what makes
		// it may use another member of the same union, or call what
		// does, and the union has another value then, which this
		// member's is not in (u.list = append(0, u.expr)).
		// And making it may claim the memory that the object is in for
		// something else, by the address of something that is empty,
		// and the object's address is one that nothing is stored
		// through then (soft.go).
		if yv := g.rv(y); inUnion(l) && strings.Contains(yv, "(") || claims(yv) {
			t := g.tmp(g.gt(y.ty()))
			g.p("%s = %s", t, yv)
			y = &goVal{node{y.ty(), e.p}, t}
		} else {
			y = &goVal{node{y.ty(), e.p}, yv}
		}
	}
	if e.op == "=" {
		if g.softPtr(e.x) {
			v = g.soften(e.x, g.rvAddr(y))
		} else {
			v = g.rv(y)
		}
		if l.goVar == "" {
			l.x = unionSet(l.x)
			g.bind(&l)
		}
	} else {
		g.bind(&l)
		cur := g.load(l)
		op := e.op[:len(e.op)-1]
		if t.isPtr() {
			v = g.soften(e.x, g.ptrAdd(cur, t, y, op == "-"))
		} else {
			s, fe := g.fenvOf(e)
			x := convertCode(cur, t.unqual(), e.ct)
			if fe {
				x = convertUnder(cur, t.unqual(), e.ct, s)
			}
			y := g.rv(y)
			if (op == "/" || op == "%") && isConstExpr(e.y) && !nonzeroConst(e.y) {
				// (A division by zero, which Go would reject.)
				y = "c23.Val(" + y + ")"
			}
			switch r := fenvArith(op, x, y, e.ct, s); {
			case e.ct.isVector():
				v = fmt.Sprintf("%s.%s%s(%s, %s)", libcAlias(simdPkg), vecName(e.ct), vecOps[op], x, y)
			case is128(e.ct):
				v = convertCode(arith128(op, x, y), e.ct, t.unqual())
			case e.ct.isCap():
				v = convertCode(capArith(op, x, y, e.ct), e.ct, t.unqual())
			case fe && r != "":
				v = convertUnder(r, e.ct, t.unqual(), s)
			case fe:
				v = convertUnder(fmt.Sprintf("(%s %s %s)", x, op, y), e.ct, t.unqual(), s)
			default:
				v = convertCode(fmt.Sprintf("(%s %s %s)", x, op, y), e.ct, t.unqual())
			}
		}
	}
	var c expr
	if e.op == "=" {
		c = e.y
	}
	if !value {
		g.storeL(l, v, c)
		return ""
	}
	if l.goVar != "" {
		g.storeL(l, v, c)
		return l.goVar
	}
	tv := g.tmp(g.gt(t))
	if c, ok := e.y.(*intConst); ok && e.op == "=" && !(t.isPtr() || t.kind == kNullptr) {
		v = constLit(t, c.v)
	}
	g.p("%s = %s", tv, v)
	g.storeL(l, tv, nil)
	if l.f != nil {
		return g.bitLoad(l.addr, l.f)
	}
	return tv
}

// moveCode copies a struct (or array) of type t from src to dst.
func moveCode(dst, src string, t *ctype) string {
	return fmt.Sprintf("c23.Move(%s, %s, %d)", dst, src, t.sizeof())
}

// claims reports whether evaluating the Go expression v may claim memory: it
// has a conversion or a call of the program's in it.
func claims(v string) bool {
	return strings.Contains(v, "unsafe.") || strings.Contains(v, "c0_") || strings.Contains(v, "c_") || strings.Contains(v, "Firm(") || strings.Contains(v, "c23.Union")
}

func (g *gen) incDec(e *incDec, value bool) string {
	t := e.t
	l := g.lv(e.x)
	if isAtomic(l) {
		g.bind(&l)
		old, new := g.atomicUpdate(l, func(cur string) string {
			switch {
			case t.isPtr():
				n := g.elemSize(t)
				if e.op == "--" {
					n = -n
				}
				return fmt.Sprintf("c23.Add(%s, %d)", cur, addrOff(n))
			case t.isCap():
				return fmt.Sprintf("c23.Add(%s, %s1)", cur, map[bool]string{true: "-"}[e.op == "--"])
			case t.kind == kBool:
				if e.op == "++" {
					return "uint8(1)"
				}
				return fmt.Sprintf("(1 - %s)", cur)
			}
			return fmt.Sprintf("(%s %s 1)", cur, e.op[:1])
		})
		if e.post {
			return old
		}
		return new
	}
	s, fe := g.fenvOf(e)
	fe = fe && t.isFloat() && s.runtime()
	if !value && l.goVar != "" && t.isArith() && t.kind != kBool && !t.isBitInt() && !is128(t) && !fe && !t.isCap() {
		g.p("%s%s", l.goVar, e.op)
		return ""
	}
	if !value && l.x != "" && l.f == nil && t.isArith() && t.kind != kBool && !t.isBitInt() && !is128(t) && !fe && !t.isCap() && t.kind != kLDouble && t.kind != kComplex {
		g.p("%s%s", l.x, e.op)
		return ""
	}
	g.bind(&l)
	old := g.load(l)
	var res string
	if value && e.post {
		o := g.tmp(g.gt(t))
		g.p("%s = %s", o, old)
		old, res = o, o
	}
	var nv string
	switch {
	case t.isPtr():
		nv = g.soften(e.x, g.ptrAdd(old, t, &intConst{node{tLong, e.p}, 1}, e.op == "--"))
	case t.isCap():
		nv = capArith(e.op[:1], old, "c23.IntToCap(1)", t)
	case t.kind == kBool:
		if e.op == "++" {
			nv = "uint8(1)"
		} else {
			nv = fmt.Sprintf("(1 - %s)", old)
		}
	case is128(t):
		nv = arith128(e.op[:1], old, constLit(t, 1))
	case fe:
		nv = fenvArith(e.op[:1], old, "1", t, s)
	default:
		op := e.op[:1]
		nv = wrapBits(fmt.Sprintf("(%s %s 1)", old, op), t)
	}
	if value && !e.post {
		n := g.tmp(g.gt(t))
		g.p("%s = %s", n, nv)
		nv, res = n, n
	}
	g.storeL(l, nv, nil)
	if l.f != nil && value && !e.post {
		return g.bitLoad(l.addr, l.f)
	}
	return res
}

func (g *gen) condExpr(e *cond) string {
	if e.x == e.c && e.t.kind != kVoid {
		return g.elvis(e)
	}
	c := g.cond(e.c)
	if e.t.kind == kVoid {
		g.p("if %s {", c)
		g.effect(e.x)
		g.p("} else {")
		g.effect(e.y)
		g.p("}")
		return ""
	}
	var x, y string
	preX := g.capture(func() { x = g.armValue(e.x, e.t) })
	preY := g.capture(func() { y = g.armValue(e.y, e.t) })
	if preX == "" && preY == "" && isPure(x) && isPure(y) {
		return fmt.Sprintf("c23.If(%s, %s, %s)", c, x, y)
	}
	t := g.tmp(g.gt(e.t))
	g.p("if %s {", c)
	g.out.WriteString(preX)
	g.p("%s = %s", t, x)
	g.p("} else {")
	g.out.WriteString(preY)
	g.p("%s = %s", t, y)
	g.p("}")
	return t
}

// armValue is the value of an operand of a conditional of type t. A
// pointer's type may be another than t, the composite of the two: with
// the length of an array that only the other operand's type has.
func (g *gen) armValue(x expr, t *ctype) string {
	v := g.rv(x)
	if t.isPtr() && x.ty().isPtr() {
		v = g.retype(v, g.gt(x.ty()), g.gt(t))
	}
	return v
}

// elvis generates GNU's c ?: y, with c evaluated once.
func (g *gen) elvis(e *cond) string {
	{
		t := g.tmp(g.gt(e.t))
		g.p("%s = %s", t, g.rv(e.x))
		var y string
		preY := g.capture(func() { y = g.rv(e.y) })
		truth := t + " != 0"
		if goType(e.t) == "*c23.Void" {
			truth = "c23.Addr(" + t + ") != 0"
		}
		g.p("if %s {", truth)
		g.p("} else {")
		g.out.WriteString(preY)
		g.p("%s = %s", t, y)
		g.p("}")
		return t
	}
}

// isPure reports whether evaluating the Go expression s can have no
// effect and cannot fail: no call but conversions, no memory.
// isPure reports whether the Go expression s may be evaluated where C
// does not evaluate it, as an operand of c23.If is: a name, or a
// constant. Not what loads through a pointer (p.f, where p may be null:
// c ? p->f : 0), indexes, or divides.
func isPure(s string) bool {
	if isConvLit(s) {
		return true
	}
	body := strings.TrimPrefix(s, "c23.")
	if i := strings.Index(body, "("); i > 0 && strings.HasSuffix(body, ")") && isWord(body[:i]) {
		// A constant of a type: c23.Int(5), c23.Double(0.5).
		arg := strings.TrimPrefix(body[i+1:len(body)-1], "-")
		if arg == "" {
			return false
		}
		for _, c := range arg {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == 'x' || c == '.' || c == '_') {
				return false
			}
		}
		return true
	}
	return isWord(strings.TrimPrefix(body, "-"))
}

// isWord reports whether s is a name or a number.
func isWord(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func isConvLit(s string) bool {
	i := strings.Index(s, "(")
	if i < 0 || !strings.HasSuffix(s, ")") {
		return false
	}
	switch s[:i] {
	case "int8", "uint8", "int16", "uint16", "int32", "uint32", "int64", "uint64", "float32", "float64":
		return !strings.ContainsAny(s[i+1:len(s)-1], "()")
	}
	return false
}

func (g *gen) stmtExprCode(e *stmtExpr, value bool) string {
	body := func() {
		for _, s := range e.body.list {
			if g.flatSt != nil && g.flatSt.in == 0 {
				g.flatStmt(s)
			} else {
				g.stmt(s)
			}
		}
	}
	if e.t.kind == kVoid || !value {
		body()
		if e.last != nil {
			g.effect(e.last)
		}
		return ""
	}
	t := g.tmp(g.gt(e.t))
	body()
	g.p("%s = %s", t, g.rv(e.last))
	return t
}

// Calls.

// funcName is the Go function a call of s calls.
func (g *gen) funcName(s *symbol, at pos) string {
	if s.nested {
		return g.localName(s)
	}
	def := s
	if s.linkage == 'e' {
		if d := g.ext[s.name]; d != nil {
			def = d
		}
	}
	if !def.defined {
		if n, ok := libc[s.name]; ok {
			return g.libcFunc(n)
		}
		if n, ok := goFunc(s); ok {
			return g.libcFunc(n)
		}
		if s.weak || def.weak {
			return ""
		}
		if g.o.unit != "" {
			// Another unit's, perhaps: declared, as C declares it.
			if g.stubs == nil {
				g.stubs = map[*symbol]bool{}
			}
			if !g.stubs[def] {
				g.stubs[def] = true
				ft := def.t.fn
				names := []string{}
				for i := range ft.params {
					names = append(names, fmt.Sprintf("a%d", i))
				}
				fmt.Fprintf(&g.funcs, "func %s%s\n\n", g.names[def], strings.TrimPrefix(g.funcSig(ft, names), "func"))
				g.info.undef(g.names[def], s.name)
				g.info.sig(g.names[def], g.unitSig(def, def.t))
			}
			return g.names[def]
		}
		if !g.o.undef {
			g.errorf(at, "undefined reference to %q", s.name)
		}
		// A function that panics when it is called.
		if g.stubs == nil {
			g.stubs = map[*symbol]bool{}
		}
		if !g.stubs[def] {
			g.stubs[def] = true
			ft := def.t.fn
			names := []string{}
			for i := range ft.params {
				names = append(names, fmt.Sprintf("a%d", i))
			}
			sig := strings.TrimPrefix(g.funcSig(ft, names), "func")
			fmt.Fprintf(&g.funcs, "func %s%s {\n\tpanic(%q)\n}\n\n", g.names[def], sig, "cc: call of the undefined function "+s.name)
		}
	}
	return g.names[def]
}

// funcPtr is the *c23.Void to a function: its descriptor.
func (g *gen) funcPtr(s *symbol) string {
	return g.tfuncPtr(s)

}

func (g *gen) callCode(c *call) string {
	return g.tcall(c)

}

// calleeType is the type of the function s calls: as its definition (or
// its library header) declares it.
func (g *gen) calleeType(s *symbol) *ctype {
	if s.linkage == 'e' {
		if d := g.ext[s.name]; d != nil && d.defined {
			return d.t
		}
	}
	if s.defined {
		return s.t
	}
	if _, ok := libc[s.name]; ok {
		return libcType(s.name)
	}
	return nil
}

// abiConvert converts an argument a (Go value v) to a parameter of type to.
func abiConvert(v string, a expr, to *ctype) string {
	from := a.ty()
	if compatible(from.unqual(), to.unqual()) || !from.isScalar() || !to.isScalar() {
		return v
	}
	if c, ok := a.(*intConst); ok && to.isInteger() {
		return constLit(to, c.v)
	}
	return convertCode(v, from, to)
}

// allocCall generates malloc, calloc or realloc whose result is converted
// to the pointer type to: memory typed as to's elements, so that C keeps
// its pointers in it as Go pointers.
func (g *gen) allocCall(c *call, to *ctype) (string, bool) {
	d, ok := c.fn.(*decay)
	if !ok {
		return "", false
	}
	v, ok := d.x.(*varRef)
	if !ok || v.sym.kind != symFunc || v.sym.defined || g.ext[v.sym.name] != nil && g.ext[v.sym.name].defined {
		return "", false
	}
	e := to.elem
	switch e.kind {
	case kVoid, kChar, kSChar, kUChar, kFunc:
		return "", false
	case kStruct:
		if !e.rec.complete {
			return "", false
		}
	case kArray:
		if e.isVLA() {
			return "", false
		}
	}
	if !hasPointers(e) {
		// Scalars only: untyped memory, which may still come to hold
		// pointers (a header before the memory a pointer to it gives
		// out, as allocators do).
		return "", false
	}
	m := g.mirror(e)
	switch v.sym.name {
	case "malloc":
		return fmt.Sprintf("c23.NewArrayT(%s, uintptr(%s))", g.typeDesc(m), g.rv(c.args[0])), true
	case "calloc":
		return fmt.Sprintf("c23.NewArrayT(%s, uintptr(%s) * uintptr(%s))", g.typeDesc(m), g.rv(c.args[0]), g.rv(c.args[1])), true
	case "realloc":
		return fmt.Sprintf("c23.ReallocOf[%s](%s, uintptr(%s))", m, g.rv(c.args[0]), g.rv(c.args[1])), true
	}
	return "", false
}

func (g *gen) vaOp(e *vaOp) string {
	switch e.op {
	case "start":
		l := g.lv(e.ap)
		g.storeL(l, "c23.VaStart(va)", nil)
	case "end":
		g.effect(e.ap)
	case "copy":
		l := g.lv(e.ap)
		g.storeL(l, fmt.Sprintf("c23.VaCopy(%s)", g.orv(e.src)), nil)
	case "arg":
		ap := g.orv(e.ap)
		if e.t.kind == kStruct {
			return fmt.Sprintf("c23.VaArgPtr(%s)", ap)
		}
		return fmt.Sprintf("c23.VaArg[%s](%s)", goType(e.t), ap)
	}
	return ""
}

func (g *gen) builtinCode(e *builtinCall) string {
	if v, ok := g.tbuiltin(e); ok {
		return v
	}

	switch e.name {
	case "trap":
		return "c23.Trap()"
	case "conj":
		x := g.tmp(g.gt(e.t))
		g.p("%s = %s", x, g.orv(e.args[0]))
		return fmt.Sprintf("complex(real(%s), -imag(%s))", x, x)
	case "cxx_zero":
		g.p("c23.Memset(%s, 0, %d)", g.orv(e.args[0]), e.args[1].(*intConst).v)
		return ""
	case "cxx_copy":
		g.p("c23.Memmove(%s, %s, %d)", g.orv(e.args[0]), g.orv(e.args[1]), e.args[2].(*intConst).v)
		return ""
	case "creal":
		return fmt.Sprintf("real(%s)", g.orv(e.args[0]))
	case "cimag":
		return fmt.Sprintf("imag(%s)", g.orv(e.args[0]))
	case "complex":
		return fmt.Sprintf("complex(%s, %s)", g.orv(e.args[0]), g.orv(e.args[1]))
	case "overflow":
		op := e.args[0].(*intConst).v
		a, b := e.args[1], e.args[2]
		rt := e.args[4].ty()
		pred := e.args[5].(*intConst).v != 0
		code := fmt.Sprintf("c23.Overflow(%d, int64(%s), %v, int64(%s), %v, %d, %v)", op,
			g.rv(a), a.ty().isUnsigned(), g.rv(b), b.ty().isUnsigned(), rt.width(), rt.isUnsigned())
		v, over := g.tmp("int64"), g.tmp("bool")
		g.p("%s, %s = %s", v, over, code)
		if !pred {
			g.store(g.orv(e.args[3]), rt, convertCode(v, tLLong, rt), nil)
		} else {
			g.effect(e.args[3])
		}
		return fmt.Sprintf("c23.B2U8(%s)", over)
	case "atomic_load":
		if e.t.kind == kStruct {
			return g.load(lval{addr: g.orv(e.args[0]), t: e.t.qualified(qAtomic)})
		}
		return atomicLoad(g.orv(e.args[0]), e.t)
	case "atomic_store":
		p, v := g.orv(e.args[0]), g.orv(e.args[1])
		g.storeL(lval{addr: p, t: e.args[0].ty().elem.qualified(qAtomic)}, v, e.args[1])
		return ""
	case "atomic_fetch":
		p := g.orv(e.args[0])
		op := e.args[1].(*intConst).v
		v := g.orv(e.args[2])
		et := e.args[0].ty().elem
		if et.kind == kStruct {
			old := g.cellTmp(et.unqual())
			g.p("c23.AtomicSwapAgg(%s, %s, %s, %d)", p, old, v, et.sizeof())
			return old
		}
		if goType(et) == "*c23.Void" {
			if op == '=' {
				return fmt.Sprintf("c23.AtomicFetch%s(%s, '=', 0, %s)", atomicWord(et), p, v)
			}
			n := fmt.Sprintf("int(%s)*%d", v, max(elemSizeOf(et.unqual()), 1))
			if op == '-' {
				n = "-" + n
			}
			return fmt.Sprintf("c23.AtomicFetch%s(%s, '+', %s, nil)", atomicWord(et), p, n)
		}
		if n := atomicBits(et); n != 0 {
			if name := map[int64]string{'+': "Add", '-': "Sub", '=': "Swap"}[op]; name != "" {
				return fmt.Sprintf("c23.Atomic%s%d(%s, %s(%s))", name, n, p, goType(et), v)
			}
		}
		return fmt.Sprintf("c23.AtomicFetch(%s, %d, %s(%s))", p, op, goType(et), v)
	case "atomic_cmpxchg":
		p, ex, d := g.orv(e.args[0]), g.orv(e.args[1]), g.orv(e.args[2])
		et := e.args[0].ty().elem
		if et.kind == kStruct {
			return fmt.Sprintf("c23.B2U8(c23.AtomicCmpXchgAgg(%s, %s, %s, %d))", p, ex, d, et.sizeof())
		}
		if goType(et) == "*c23.Void" {
			return fmt.Sprintf("uint8(c23.AtomicCmpXchg%s(%s, %s, %s))", atomicWord(et), p, ex, d)
		}
		if n := atomicBits(et); n != 0 {
			return fmt.Sprintf("uint8(c23.AtomicCmpXchg%d(%s, %s, %s(%s)))", n, p, ex, goType(et), d)
		}
		return fmt.Sprintf("uint8(c23.AtomicCmpXchg(%s, %s, %s(%s)))", p, ex, goType(et), d)
	case "atomic_fence":
		return "c23.Fence()"
	case "alloca":
		return fmt.Sprintf("c23.Malloc(%s)", libcConv(g.orv(e.args[0]), e.args[0].ty(), true))
	case "setjmp":
		k := e.args[1].(*intConst).v
		t := g.tmp("int32")
		if len(e.args) == 3 {
			g.p("%s = c23.Sigsetjmp(%s, __jf, %d, %s)", t, g.orv(e.args[0]), k, g.orv(e.args[2]))
		} else {
			g.p("%s = c23.Setjmp(%s, __jf, %d)", t, g.orv(e.args[0]), k)
		}
		// longjmp comes back here.
		g.p("J%d:", k)
		g.p("if __jsite == %d {", k)
		g.p("%s, __jsite = __jval, 0", t)
		g.p("}")
		return t
	case "assert":
		return fmt.Sprintf("c23.AssertC(%s, %s, %s, %s)", g.cond(e.args[0]), g.orv(e.args[1]), g.orv(e.args[2]), g.orv(e.args[3]))
	}
	if name, ok := strings.CutPrefix(e.name, "vec:"); ok {
		return g.vecCode(name, e)
	}
	if strings.HasPrefix(e.name, "bits:") {
		return fmt.Sprintf("c23.%s(%s)", e.name[5:], g.orv(e.args[0]))
	}
	g.errorf(e.p, "internal error: builtin %s", e.name)
	return ""
}

// hasPointers reports whether a value of t holds a pointer.
func hasPointers(t *ctype) bool {
	switch t.kind {
	case kPtr, kVaList, kNullptr, kIntCap, kUIntCap:
		return true
	case kArray:
		return t.store != nil || hasPointers(t.elem)
	case kStruct:
		for _, f := range t.rec.fields {
			if hasPointers(f.t) {
				return true
			}
		}
	}
	return false
}

// directScalar reports whether a t in an object Go reaches directly is
// loaded and stored as Go's value of it: a scalar that is not a pointer
// (whose capability c23 keeps) or atomic, and whose mirror is its Go type.
func directScalar(t *ctype) bool {
	if t.q&qAtomic != 0 {
		return false
	}
	switch {
	case t.isInteger():
		return !is128(t) && !t.isCap() // an intcap's memory is an Intcap
	case t.kind == kFloat || t.kind == kDouble || t.isVector():
		return true
	}
	return false
}

// capValue is the integer that x, of intcap type t, is: an int for an
// intptr_t, a uintptr for a uintptr_t.
func capValue(x string, t *ctype) string {
	if t.kind == kIntCap {
		return "c23.CapSintOf(" + x + ")"
	}
	return "c23.CapUint(" + x + ")"
}

// capArith is x op y in intcap type t: of the integers, and a pointer
// still where one of them is and the result is in its object
// (internal/c23's intcap.go).
func capArith(op, x, y string, t *ctype) string {
	signed := t.kind == kIntCap
	if op == "<<" || op == ">>" {
		return fmt.Sprintf("c23.CapShift('%c', %s, uint64(%s), %t)", op[0], x, y, signed)
	}
	return fmt.Sprintf("c23.CapArith('%s', %s, %s, %t)", op, x, y, signed)
}

// nonzeroConst reports whether e is an integer constant that is not 0,
// or a floating constant that is not 0: a divisor Go takes as it is.
func nonzeroConst(e expr) bool {
	switch c := e.(type) {
	case *intConst:
		return c.v != 0
	case *floatConst:
		return c.v != 0
	}
	return false
}
