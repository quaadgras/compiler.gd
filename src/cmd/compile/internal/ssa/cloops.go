// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssa

import (
	"cmd/compile/internal/ir"
)

// cloops makes, of a loop of C's that checks pointers which step or are
// indexed through it by the same amount in each iteration, a second loop
// that does not check them, and that runs for as many iterations as one
// look before it knows them all to pass for (doc/gd/cc-loops.md):
//
//	n = the iterations that the checks are known to pass for
//	if n >= cLoopMin {
//		for d = 0; d < n; d++ { the body, without those checks }
//	}
//	the loop, from the iteration that is next, with every check
//
// The loop itself stays, and does what the copy does not: the copy may
// end at any iteration, and each of its iterations does what that of
// the loop would have done. So a pointer that does not pass is one that
// the loop sees, where it saw it before.
//
// It runs before cheaders, which gives it what the pointers point into
// (OpC23Off, OpC23Lim), and before anything moved the values that ssagen
// made: a C23Slow is the control of the block that made it, its first
// successor is the block of the call, and what follows both is a phi.
func cloops(f *Func) {
	if !f.Config.gd.CObjects || !f.Config.CHeaders() || f.Config.gd.Debug.CLoops == 1 || f.Config.arch == "wasm" {
		return
	}
	any := false
	for _, b := range f.Blocks {
		if b.Kind == BlockIf && b.Controls[0].Op == OpC23Slow {
			any = true
			break
		}
	}
	if !any {
		return
	}
	done := map[*Block]bool{}
	made := false
	for n := 0; n < cLoopsMax; n++ {
		again := cLoopNext(f, done)
		made = made || again
		if !again {
			break
		}
	}
	if made {
		deadcode(f)
		copyelim(f)
		deadcode(f)
	}
}

const (
	// cLoopMin is the fewest iterations that the copy of a loop is
	// entered for.
	cLoopMin = 8
	// cLoopsMax is the most loops of a function that are copied.
	cLoopsMax = 200
	// cLoopValues and cLoopBlocks are the size of the largest loop that
	// is copied, without the calls of the checks that the copy leaves
	// out.
	cLoopValues = 400
	cLoopBlocks = 48
)

// cStride is what a value changes by in each iteration of a loop:
// c + k*v, where v is an integer that the loop does not change. It is
// that number modulo the size of the value.
type cStride struct {
	c, k int64
	v    *Value
}

func (s cStride) zero() bool { return s.c == 0 && s.v == nil }

func (s cStride) scale(k int64) cStride {
	if k == 0 || s.v == nil {
		return cStride{c: s.c * k}
	}
	return cStride{s.c * k, s.k * k, s.v}
}

func (s cStride) add(t cStride) (cStride, bool) {
	switch {
	case t.v == nil:
		s.c += t.c
		return s, true
	case s.v == nil:
		t.c += s.c
		return t, true
	case s.v == t.v:
		s.c, s.k = s.c+t.c, s.k+t.k
		if s.k == 0 {
			s.v = nil
		}
		return s, true
	}
	return cStride{}, false
}

// A cSite is a check of the loop: a C23Slow, with where its two ways
// join.
type cSite struct {
	v    *Value
	join *Block
	fast int  // the predecessor of join that is the way without the call
	call bool // the other way is an ordinary call, which may claim memory
	drop string
	q    *Value // what is checked, without the checks before it
	s    cStride
	root *Value
	typ  *Value // the type, of a conversion to one with typed pointers
}

// A cLoop is a loop that is looked at.
type cLoop struct {
	f      *Func
	sdom   SparseTree
	header *Block
	blocks []*Block // in reverse postorder
	in     map[*Block]bool
	slow   map[*Block]*cSite // the blocks of the checks' calls
	pre    int               // the header's predecessor that is not in the loop
	sites  []*cSite
	joins  map[*Block]*cSite
	checks map[*Block]*cSite // by the block that ends with it
	args   map[*Value]bool   // what the sites that are left out check
	memPhi *Value
	calls  bool // the loop calls something besides the checks
	stores bool // it stores something, or calls
	still  bool // nothing in the copy changes what is in memory
	loads  bool // something that is loaded in the loop is loaded before it

	memo map[*Value]affine
	tags map[*Value]bool // the pointers that must begin without bits
	exts map[*Value]cStride
}

type affine struct {
	s  cStride
	ok bool
}

// cLoopNext copies the first loop of f that can be and that is not in
// done. It reports whether it copied one.
func cLoopNext(f *Func, done map[*Block]bool) bool {
	ln := f.loopnest()
	if ln.hasIrreducible {
		return false
	}
	var root func(*Value) *Value
	inner := map[*loop][]*Block{}
	po := f.postorder()
	for i := len(po) - 1; i >= 0; i-- {
		b := po[i]
		if l := ln.b2l[b.ID]; l != nil && l.isInner && !done[l.header] {
			inner[l] = append(inner[l], b)
		}
	}
	for i := len(po) - 1; i >= 0; i-- {
		h := po[i]
		l := ln.b2l[h.ID]
		if l == nil || l.header != h || inner[l] == nil {
			continue
		}
		done[h] = true
		lp := &cLoop{f: f, sdom: ln.sdom, header: h, blocks: inner[l]}
		why := lp.find()
		if why == "none" {
			continue
		}
		if why == "" {
			if root == nil {
				root = cRoots(f)
			}
			why = lp.analyze(root)
		}
		if f.Config.gd.Debug.CLoops == 2 {
			lp.report(why)
		}
		if why != "" {
			continue
		}
		nb := f.NumBlocks()
		lp.copy()
		// (The copy is not looked at again.)
		for _, b := range f.Blocks {
			if int(b.ID) >= nb {
				done[b] = true
			}
		}
		return true
	}
	return false
}

func (l *cLoop) report(why string) {
	n := 0
	for _, s := range l.sites {
		if s.drop == "" {
			n++
		}
	}
	if why == "" {
		why = "copied"
	}
	l.f.Warnl(l.header.Pos, "cloops: %s: %d of %d checks, %d blocks", why, n, len(l.sites), len(l.blocks))
	for _, s := range l.sites {
		d := s.drop
		if d == "" {
			d = "left out"
		}
		l.f.Warnl(s.v.Pos, "cloops: check %d of %d bytes: %s", s.v.AuxInt&0xff, s.v.AuxInt>>16, d)
	}
}

// find finds the loop's checks, and says why the loop is not to be
// copied: "none" if it has none.
func (l *cLoop) find() string {
	l.in = map[*Block]bool{}
	l.slow = map[*Block]*cSite{}
	l.joins = map[*Block]*cSite{}
	l.checks = map[*Block]*cSite{}
	for _, b := range l.blocks {
		l.in[b] = true
	}
	why := ""
	for _, b := range l.blocks {
		if b.Kind != BlockPlain && b.Kind != BlockIf {
			why = "block " + b.Kind.String()
		}
		if b.Kind != BlockIf || b.Controls[0].Op != OpC23Slow || b.Controls[0].Block != b {
			continue
		}
		s := &cSite{v: b.Controls[0]}
		l.sites = append(l.sites, s)
		l.checks[b] = s
		slow, fast := b.Succs[0].b, b.Succs[1].b
		if slow.Kind != BlockPlain || len(slow.Preds) != 1 || !l.in[slow] {
			s.drop = "shape"
			continue
		}
		s.join = slow.Succs[0].b
		switch {
		case fast == s.join:
			s.fast = b.Succs[1].i
		case fast.Kind == BlockPlain && len(fast.Preds) == 1 && fast.Succs[0].b == s.join && len(fast.Values) == 0:
			s.fast = fast.Succs[0].i
		default:
			s.drop = "shape"
			continue
		}
		if len(s.join.Preds) != 2 || s.join == l.header {
			s.drop = "shape"
			continue
		}
		for _, v := range slow.Values {
			if v.Op.IsCall() {
				s.call = true
			}
		}
		l.slow[slow] = s
		l.joins[s.join] = s
	}
	if len(l.sites) == 0 {
		return "none"
	}
	if why != "" {
		return why
	}
	h := l.header
	n := 0
	for i, e := range h.Preds {
		if !l.in[e.b] {
			l.pre = i
			n++
		}
	}
	if n != 1 {
		return "entries"
	}
	for _, v := range h.Values {
		if v.Op == OpPhi && v.Type.IsMemory() {
			l.memPhi = v
		}
	}
	values, blocks := 0, 0
	for _, b := range l.blocks {
		if l.slow[b] != nil {
			continue
		}
		blocks++
		values += len(b.Values)
		for _, v := range b.Values {
			if v.Op.IsCall() {
				l.calls = true
			}
			if v.Type.IsMemory() && v.Op != OpPhi && !(v.Op == OpSelect1 && l.slow[b] != nil) {
				l.stores = true
			}
			if v.Op == OpPhi && b == h && v.Type.IsMemory() && v != l.memPhi {
				return "memory"
			}
		}
	}
	if values > cLoopValues || blocks > cLoopBlocks {
		return "size"
	}
	return ""
}

// resolve returns the value that v is if the checks that are left out
// pass: what a check was given, for the phi after it.
func (l *cLoop) resolve(v *Value) *Value {
	for {
		switch v.Op {
		case OpCopy:
			v = v.Args[0]
			continue
		case OpPhi:
			if s := l.joins[v.Block]; s != nil && s.drop == "" {
				v = v.Args[s.fast]
				continue
			}
		}
		return v
	}
}

// ptrBase returns the pointer p that v is the address of, without the
// bits that no address has: what ssagen makes of a pointer of C's that
// is converted to an integer.
func cPtrBase(v *Value) *Value {
	if v.Op == OpOr64 {
		v = v.Args[0]
		if v.Op != OpAnd64 {
			return nil
		}
	}
	if v.Op != OpAnd64 {
		return nil
	}
	x := v.Args[0]
	c := v.Args[1]
	if c.Op != OpConst64 {
		x, c = c, x
	}
	if c.Op != OpConst64 || c.AuxInt != CAddr || x.Op != OpConvert || !x.Args[0].Type.IsPtrShaped() {
		return nil
	}
	return x.Args[0]
}

// clean reports whether the pointer p, which steps through the loop,
// has none of the bits that no address has in any iteration that the
// copy runs: a check that is left out says so of it, or it is a phi of
// the header, whose steps are such and whose first value is looked at.
func (l *cLoop) clean(p *Value) bool {
	for {
		p = l.resolve(p)
		switch p.Op {
		case OpOffPtr, OpNilCheck:
			p = p.Args[0]
			continue
		}
		break
	}
	if p.Op == OpPhi && p.Block == l.header {
		l.tags[p] = true
		return true
	}
	return l.args[p]
}

// aff returns what v changes by in each iteration, if that is one
// number for all of them.
func (l *cLoop) aff(v *Value) (cStride, bool) {
	if !l.in[v.Block] {
		return cStride{}, true
	}
	if m, ok := l.memo[v]; ok {
		return m.s, m.ok
	}
	l.memo[v] = affine{} // (while it is looked at)
	s, ok := l.aff1(v)
	l.memo[v] = affine{s, ok}
	return s, ok
}

func (l *cLoop) aff1(v *Value) (cStride, bool) {
	var none cStride
	if r := l.resolve(v); r != v {
		return l.aff(r)
	}
	switch v.Op {
	case OpConst64, OpConst32, OpConst16, OpConst8, OpConstBool, OpConstNil, OpAddr, OpLocalAddr, OpSB, OpSP:
		return none, true
	case OpPhi:
		if v.Block != l.header {
			// One that all of its ways give the same.
			x := l.resolve(v.Args[0])
			for _, a := range v.Args[1:] {
				if l.resolve(a) != x {
					return none, false
				}
			}
			return l.aff(x)
		}
		if !v.Type.IsPtrShaped() && !v.Type.IsInteger() {
			return none, false
		}
		var s cStride
		first := true
		for i, a := range v.Args {
			if i == l.pre {
				continue
			}
			t, ok := l.step(a, v)
			if !ok || !first && t != s {
				return none, false
			}
			s, first = t, false
		}
		return s, true
	case OpNilCheck, OpConvert, OpOffPtr:
		return l.aff(v.Args[0])
	case OpLoad:
		if s, ok := l.aff(v.Args[0]); !ok || !s.zero() || !l.loadable(v) {
			return none, false
		}
		l.loads = l.loads || v.Block != l.header
		return none, true
	case OpPtrIndex:
		s, ok := l.aff(v.Args[0])
		t, ok2 := l.aff(v.Args[1])
		if !ok || !ok2 {
			return none, false
		}
		return s.add(t.scale(v.Type.Elem().Size()))
	case OpAdd64, OpAdd32, OpAdd16, OpAdd8, OpAddPtr, OpSub64, OpSub32, OpSub16, OpSub8:
		s, ok := l.aff(v.Args[0])
		t, ok2 := l.aff(v.Args[1])
		if !ok || !ok2 {
			return none, false
		}
		switch v.Op {
		case OpSub64, OpSub32, OpSub16, OpSub8:
			t = t.scale(-1)
		}
		return s.add(t)
	case OpMul64, OpMul32:
		s, ok := l.aff(v.Args[0])
		t, ok2 := l.aff(v.Args[1])
		if !ok || !ok2 {
			return none, false
		}
		x := v.Args[1]
		if s.zero() {
			s, t, x = t, s, v.Args[0]
		}
		switch {
		case s.zero():
			return none, true
		case !t.zero():
			return none, false
		case x.Op == OpConst64 || x.Op == OpConst32:
			return s.scale(x.AuxInt), true
		case s.v != nil:
			return none, false
		}
		return cStride{0, s.c, l.resolve(x)}, true
	case OpLsh64x64, OpLsh32x64:
		s, ok := l.aff(v.Args[0])
		t, ok2 := l.aff(v.Args[1])
		if !ok || !ok2 || !t.zero() {
			return none, false
		}
		if s.zero() {
			return none, true
		}
		if c := v.Args[1]; c.Op == OpConst64 && uint64(c.AuxInt) < 32 {
			return s.scale(1 << uint(c.AuxInt)), true
		}
		return none, false
	case OpTrunc64to32, OpTrunc64to16, OpTrunc64to8, OpTrunc32to16, OpTrunc32to8, OpTrunc16to8:
		return l.aff(v.Args[0])
	case OpSignExt32to64, OpSignExt16to64, OpSignExt8to64, OpSignExt16to32, OpSignExt8to32,
		OpZeroExt32to64, OpZeroExt16to64, OpZeroExt8to64, OpZeroExt16to32, OpZeroExt8to32:
		// The same number, as long as what is extended does not
		// wrap.
		s, ok := l.aff(v.Args[0])
		if ok && !s.zero() {
			l.exts[v] = s
		}
		return s, ok
	case OpAnd64, OpOr64:
		if p := cPtrBase(v); p != nil {
			s, ok := l.aff(p)
			if !ok || s.zero() {
				return s, ok
			}
			return s, l.clean(p)
		}
		fallthrough
	case OpAnd32, OpOr32, OpXor32, OpXor64, OpCom32, OpCom64, OpNeg32, OpNeg64,
		OpRsh64x64, OpRsh64Ux64, OpRsh32x64, OpRsh32Ux64:
		for _, a := range v.Args {
			if s, ok := l.aff(a); !ok || !s.zero() {
				return none, false
			}
		}
		return none, true
	}
	return none, false
}

// loadable reports whether what v loads, from an address that does not
// change, can be loaded before the loop instead: nothing in the copy
// changes what is in memory, and the first iteration comes to it. That
// is so of the header, and if the loop's condition is known to let one
// through (condition), of a block that every way through the loop goes
// through, before any other way out of it.
//
// (Another thread may store there. The copy then uses what it held, as
// if it had loaded it a little earlier.)
func (l *cLoop) loadable(v *Value) bool {
	if !l.still {
		return false
	}
	if v.Block == l.header {
		return true
	}
	if l.slow[v.Block] != nil {
		return false
	}
	test := l.test()
	for i, e := range l.header.Preds {
		if i != l.pre && !l.sdom.IsAncestorEq(v.Block, e.b) {
			return false
		}
	}
	for _, b := range l.blocks {
		for _, e := range b.Succs {
			if !l.in[e.b] && b != test && !l.sdom.IsAncestorEq(v.Block, b) {
				return false
			}
		}
	}
	return true
}

// step returns what a is more than the phi p of the header.
func (l *cLoop) step(a, p *Value) (cStride, bool) {
	var s, none cStride
	ok := true
	add := func(x *Value, sign int64) bool {
		if t, ok := l.aff(x); !ok || !t.zero() {
			return false
		}
		t := cStride{0, sign, l.resolve(x)}
		if t.v.isGenericIntConst() {
			t = cStride{c: sign * t.v.AuxInt}
		}
		s, ok = s.add(t)
		return ok
	}
	for n := 0; n < 32; n++ {
		a = l.resolve(a)
		if a == p {
			return s, true
		}
		if !l.in[a.Block] {
			return none, false
		}
		switch a.Op {
		case OpNilCheck, OpConvert:
			a = a.Args[0]
		case OpOffPtr:
			s.c += a.AuxInt
			a = a.Args[0]
		case OpAdd64, OpAdd32, OpAdd16, OpAdd8, OpAddPtr:
			switch {
			case add(a.Args[1], 1):
				a = a.Args[0]
			case ok && a.Op != OpAddPtr && add(a.Args[0], 1):
				a = a.Args[1]
			default:
				return none, false
			}
		case OpSub64, OpSub32, OpSub16, OpSub8:
			if !add(a.Args[1], -1) {
				return none, false
			}
			a = a.Args[0]
		case OpAnd64, OpOr64:
			x := cPtrBase(a)
			if x == nil || !l.clean(x) {
				return none, false
			}
			a = x
		default:
			return none, false
		}
		if !ok {
			return none, false
		}
	}
	return none, false
}

// analyze finds the checks that the copy can leave out. It begins with
// all of them, and with what each pointer is if all pass, and looks
// again without each one that cannot be.
func (l *cLoop) analyze(root func(*Value) *Value) string {
	for {
		l.memo = map[*Value]affine{}
		l.tags = map[*Value]bool{}
		l.exts = map[*Value]cStride{}
		l.args = map[*Value]bool{}
		l.loads = false
		claims := l.calls
		for _, s := range l.sites {
			if s.drop == "" {
				if !s.firm() {
					l.args[l.resolve(s.v.Args[0])] = true
				}
			} else if s.call || s.join == nil {
				claims = true
			}
		}
		l.still = !claims && !l.stores
		left, changed := 0, false
		for _, s := range l.sites {
			if s.drop != "" {
				continue
			}
			if s.drop = l.site(s, root, claims); s.drop != "" {
				changed = true
				break
			}
			left++
		}
		if changed {
			continue
		}
		if left == 0 {
			return "no check"
		}
		if l.loads && !l.bounded() {
			// It is not known that the loop comes to what it
			// loads.
			l.stores = true
			continue
		}
		return ""
	}
}

// firm reports whether the check is Firm's: whether the pointer has the
// bit of one that nothing is loaded through.
func (s *cSite) firm() bool { return s.v.AuxInt&0xff == CSlowFirm }

// elem returns the type that the check, a conversion, is to: what its
// call is given.
func (s *cSite) elem() *Value {
	for _, v := range s.v.Block.Succs[0].b.Values {
		if v.Op == OpStaticLECall && len(v.Args) > 1 && v.Args[1].Op == OpAddr {
			return v.Args[1]
		}
	}
	return nil
}

// site says why the check s cannot be left out, or "" if it can.
func (l *cLoop) site(s *cSite, root func(*Value) *Value, claims bool) string {
	v := s.v
	check, mask, size := v.AuxInt&0xff, v.AuxInt>>8&0xff, v.AuxInt>>16
	if check == CSlowFirm {
		// The pointer of the first iteration is looked at, and each
		// after it has the bit only if that has, or if another check,
		// which is left out as well, says that it may.
		s.q = l.resolve(v.Args[0])
		st, ok := l.aff(s.q)
		switch {
		case !ok:
			return "not a step"
		case !st.zero() && !l.clean(s.q):
			return "not known to be firm"
		}
		s.s = st
		return ""
	}
	r := root(v.Args[1])
	if r == nil || !r.Type.IsPtrShaped() || r.Op == OpConstNil {
		return "root"
	}
	if st, ok := l.aff(r); r.Op != OpLocalAddr && (l.in[r.Block] && (!ok || !st.zero()) || !l.in[r.Block] && !l.sdom.IsAncestorEq(r.Block, l.header)) {
		if r.Op == OpLoad {
			return "root loaded in the loop"
		}
		return "root in the loop: " + r.Op.String()
	}
	s.root, s.q = r, l.resolve(v.Args[0])
	st, ok := l.aff(s.q)
	if !ok {
		return "not a step"
	}
	s.s = st
	if mask != 0 && (st.c&mask != 0 || st.k&mask != 0) {
		return "alignment"
	}
	if r.Op == OpLocalAddr {
		// (cSlowVariable.)
		t := r.Aux.(*ir.Name).Type()
		switch {
		case size > t.Size():
			return "variable"
		case check == CSlowArith || check == CSlowConv:
		case mask != 0 || t.HasPointers():
			return "variable"
		}
		return ""
	}
	switch check {
	case CSlowConvClaim:
		if s.typ = s.elem(); s.typ == nil {
			return "type"
		}
		fallthrough
	case CSlowConvScalar, CSlowConvUntyped:
		if claims {
			return "claims"
		}
		if size == 0 || check == CSlowConvUntyped && size != 8 {
			return "size"
		}
		if l.memPhi == nil {
			return "memory"
		}
		// What is at a word's edge is the runtime's: none is if
		// each is aligned as its size, or as a word is.
		if g := min(size&-size, 8); st.c&(g-1) != 0 || st.k&(g-1) != 0 || size > 8 && (st.c&7 != 0 || st.k&7 != 0) {
			return "alignment"
		}
	case CSlowStoreByte:
		// (Bytes are stored in words that nothing claimed, which
		// another thread may be the first to claim.)
		return "bytes stored"
	case CSlowStorePtr:
		// (A word that is claimed for a pointer to anything may be
		// claimed for a pointer of a type by another thread, which
		// takes no pointer away: what is stored is to be one of the
		// type from then on.)
		return "pointers stored"
	}
	return ""
}
