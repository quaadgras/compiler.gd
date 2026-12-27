// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssa

import (
	"cmd/compile/internal/ir"
	"cmd/compile/internal/types"
	"cmd/internal/src"
)

// A cLoopCopy is what is made of the values of a loop before it.
type cLoopCopy struct {
	*cLoop
	pos  src.XPos
	look *Block // where the number of iterations is found
	mem  *Value // the memory there
	n    *Value // the iterations so far, a uint64
	at   map[*Value]*Value
	inv  map[cStride]*Value

	rest  *Block               // where it goes if the copy may not run
	mems  map[*Block]*Value    // the memory where a block goes there
	prove func(sites []*cSite) // makes these checks before what comes next
}

// stage ends the block that the look is in: it goes on in another if the
// copy may run for enough iterations, as far as it is known.
func (c *cLoopCopy) stage() {
	b := c.look
	b.SetControl(b.NewValue2(c.pos, OpLeq64U, c.f.Config.Types.Bool, c.con(cLoopMin), c.n))
	c.look = c.f.NewBlock(BlockIf)
	c.look.Pos = c.pos
	b.AddEdgeTo(c.look)
	b.AddEdgeTo(c.rest)
	c.mems[b] = c.mem
}

// guards adds to sites the checks that are left out and that v, an
// address, comes from: what is loaded there is loaded before the loop
// only once they are made.
func (c *cLoopCopy) guards(v *Value, sites []*cSite) []*cSite {
	if !c.in[v.Block] || v.Op == OpLoad || v.Type.IsMemory() {
		return sites
	}
	if v.Op == OpPhi {
		if v.Block == c.header {
			return sites
		}
		if s := c.joins[v.Block]; s != nil && s.drop == "" {
			return append(c.guards(v.Args[s.fast], sites), s)
		}
	}
	for _, a := range v.Args {
		sites = c.guards(a, sites)
	}
	return sites
}

// copy makes the copy of the loop. The blocks, with the loop's between
// them:
//
//	pre: the pointers' objects are looked up (cheaders)
//	first: n = the iterations that the loop's condition lets through;
//	  if n >= cLoopMin goto look else rest
//	look: n = ...; if n >= cLoopMin goto words else rest
//	words: n = c23Run(...); if n >= cLoopMin goto count else rest
//	count: d = phi(0, d+1); if d < n goto the body else ended
//	  the body, whose ways back lead to count
//	ended: goto rest
//	rest: goto the loop's header
//
// first is there if the loop has such a condition, and words if a check
// asks what words are claimed for. If the loop loads a pointer that does
// not change, the checks of the address that it is loaded from are made
// before it is, and lead to rest too (stage). If it is not known how far
// the loop goes, it is asked for cLoopWords iterations at a time, and
// ended leads to first.
func (l *cLoop) copy() {
	f, h := l.f, l.header
	u64T, uintptrT := f.Config.Types.UInt64, f.Config.Types.Uintptr
	pos := h.Pos
	entry := h.Preds[l.pre]

	pre := f.NewBlock(BlockPlain)
	look := f.NewBlock(BlockIf)
	count := f.NewBlock(BlockIf)
	ended := f.NewBlock(BlockPlain)
	rest := f.NewBlock(BlockPlain)
	for _, b := range []*Block{pre, look, count, ended, rest} {
		b.Pos = pos
	}
	c := &cLoopCopy{cLoop: l, pos: pos, look: look, at: map[*Value]*Value{}, inv: map[cStride]*Value{}, rest: rest, mems: map[*Block]*Value{}}
	var phis []*Value // of the header
	for _, v := range h.Values {
		if v.Op == OpPhi {
			phis = append(phis, v)
			c.at[v] = v.Args[l.pre]
		}
	}
	again := false
	for _, s := range l.sites {
		again = again || s.drop == "" && s.words() != 0
	}
	again = again && (!l.bounded() || len(l.exits()) > 1)
	if again {
		for _, p := range phis {
			c.at[p] = look.NewValue0(p.Pos, OpPhi, p.Type)
		}
	}
	if l.memPhi != nil {
		c.mem = c.at[l.memPhi]
	} else {
		// Nothing in the loop is a memory: what it uses is from
		// before.
		for _, s := range l.sites {
			if m := s.v.MemoryArg(); !l.in[m.Block] {
				c.mem = m
			}
		}
		if c.mem == nil {
			f.Fatalf("cloops: no memory at %v", h)
		}
	}

	first := look

	// How far each pointer that is checked may go. Those that are the
	// same value are one: the nearest limit counts.
	type limit struct {
		q    *Value
		s    cStride
		root *Value
		lims map[int64]bool
		mask int64
		run  int64 // for c23Run, or 0
		typ  *Value
		also []*Value // other values that are the same as q
		end  bool     // of arithmetic whose result does not change
		done bool     // it was looked at
	}
	var limits []*limit
	ends := map[*Value]*Value{}
	byQ := map[*Value]*limit{}
	for _, s := range l.sites {
		if s.drop != "" || s.firm() {
			continue
		}
		m := byQ[s.q]
		if m == nil {
			// Another value that is the same: this runs before the
			// passes that make one of the two.
			for _, x := range limits {
				if x.root == s.root && x.s == s.s && l.same(x.q, s.q, 0) {
					m = x
					m.also = append(m.also, s.q)
					byQ[s.q] = m
					break
				}
			}
		}
		if m == nil || m.root != s.root {
			m = &limit{q: s.q, s: s.s, root: s.root, lims: map[int64]bool{}}
			limits = append(limits, m)
			if byQ[s.q] == nil {
				byQ[s.q] = m
			}
		}
		check, mask, size := s.v.AuxInt&0xff, s.v.AuxInt>>8&0xff, s.v.AuxInt>>16
		m.mask |= mask
		switch check {
		case CSlowArith:
			if s.s.zero() {
				// It may be to the end: see below.
				m.lims[CSlowAux(CSlowConv, 0, 0)] = true
				m.end = true
				break
			}
			m.lims[CSlowAux(CSlowArith, 0, 0)] = true
		default:
			m.lims[CSlowAux(CSlowConv, 0, size)] = true
		}
		if class := s.words(); class != 0 {
			m.mask |= min(size&-size, 8) - 1
			run := class | size<<8
			if m.run != 0 && m.run&0xff != class || m.typ != nil && m.typ.Aux != s.typ.Aux {
				// Never both, or not known to be: it ends at the
				// first.
				m.lims[-1] = true
			}
			m.run, m.typ = max(m.run, run), s.typ
		}
	}
	bound := func(m *limit) {
		m.done = true
		q, root := c.value(m.q), c.value(m.root)
		look := c.look
		qi := look.NewValue2(pos, OpConvert, uintptrT, q, c.mem)
		var off, lim *Value
		if m.root.Op == OpLocalAddr {
			off = look.NewValue2(pos, OpSub64, uintptrT, qi, look.NewValue2(pos, OpConvert, uintptrT, root, c.mem))
		} else {
			off = look.NewValue3(pos, OpC23Off, uintptrT, q, root, c.mem)
		}
		for _, aux := range sortedKeys(m.lims) {
			var x *Value
			switch {
			case aux == -1:
				x = f.ConstInt64(uintptrT, 0)
			case m.root.Op == OpLocalAddr:
				t := m.root.Aux.(*ir.Name).Type()
				x = f.ConstInt64(uintptrT, t.Size())
				if aux != 0 {
					x = f.ConstInt64(uintptrT, t.Size()-aux>>16+1)
				}
			default:
				x = look.NewValue2I(pos, OpC23Lim, uintptrT, aux, root, c.mem)
			}
			if lim == nil {
				lim = x
			} else {
				lim = c.min(lim, x)
			}
		}
		c.steps(off, lim, m.s)
		if m.end && len(m.lims) == 1 {
			// The limit of a loop that steps a pointer, a+n: it
			// is what the check would make of it, with the bit
			// of a pointer to an end if it is at the end.
			at := look.NewValue1(pos, OpZeroExt8to64, u64T, look.NewValue1(pos, OpCvtBoolToUint8, f.Config.Types.UInt8,
				look.NewValue2(pos, OpEq64, f.Config.Types.Bool, c.bin(OpAdd64, off, c.con(1)), lim)))
			tagged := look.NewValue2(pos, OpConvert, m.q.Type, c.bin(OpOr64, qi, c.shift(OpLsh64x64, at, 54)), c.mem)
			c.at[m.q] = tagged
			ends[m.q] = tagged
		}
		if m.mask != 0 {
			c.steps(c.bin(OpAnd64, qi, c.con(m.mask)), c.con(1), cStride{})
		}
	}
	// run asks how many of n iterations the words are claimed for, in b.
	bases := map[*Value]*Value{}
	run := func(m *limit, b *Block, n *Value) *Value {
		typ := m.typ
		if typ == nil {
			typ = f.ConstNil(f.Config.Types.BytePtr)
		} else {
			typ = c.value(typ)
		}
		aux := StaticAuxCall(f.fe.Syslook("c23Run"), f.ABIDefault.ABIAnalyzeTypes(
			[]*types.Type{types.Types[types.TUNSAFEPTR], u64T, uintptrT, uintptrT, f.Config.Types.BytePtr},
			[]*types.Type{types.Types[types.TUNSAFEPTR], u64T}))
		q, by := c.value(m.q), c.strideValue(m.s)
		call := b.NewValue0A(pos, OpStaticLECall, aux.LateExpansionResultType(), aux)
		call.AddArgs(q, n, by, f.ConstInt64(uintptrT, m.run), typ, c.mem)
		c.mem = b.NewValue1I(pos, OpSelectN, types.TypeMem, 2, call)
		bases[m.q] = b.NewValue1I(pos, OpSelectN, types.Types[types.TUNSAFEPTR], 0, call)
		m.run = 0
		return b.NewValue1I(pos, OpSelectN, u64T, 1, call)
	}
	firm := map[*Value]bool{}
	bit := func(s *cSite) bool {
		if firm[s.q] {
			return false
		}
		firm[s.q] = true
		q := c.value(s.q)
		x := c.look.NewValue2(pos, OpConvert, uintptrT, q, c.mem)
		c.steps(c.bin(OpAnd64, x, c.con(CEnd)), c.con(1), cStride{})
		return true
	}
	c.prove = func(sites []*cSite) {
		for _, s := range sites {
			if s.firm() {
				if bit(s) {
					c.stage()
				}
				continue
			}
			m := byQ[s.q]
			if m == nil || m.root != s.root {
				f.Fatalf("cloops: no limit for %v", s.v)
			}
			if m.done {
				continue
			}
			bound(m)
			c.stage()
			if m.run != 0 {
				c.n = run(m, c.look, c.n)
				c.stage()
			}
		}
	}
	stay, stayIn := l.condition(c)
	if stay != nil {
		// A loop of a few iterations is left with no more than
		// this, and what the loop loads is loaded if it comes to
		// it (loadable).
		c.stage()
	}
	for _, m := range limits {
		if !m.done {
			bound(m)
		}
	}
	for _, s := range l.sites {
		if s.drop == "" && s.firm() {
			bit(s)
		}
	}
	for _, p := range phis {
		if l.tags[p] {
			x := c.look.NewValue2(pos, OpConvert, uintptrT, c.at[p], c.mem)
			c.steps(c.shift(OpRsh64Ux64, x, 54), c.con(1), cStride{})
		}
	}
	for _, b := range l.blocks {
		for _, v := range b.Values {
			s, ok := l.exts[v]
			if !ok {
				continue
			}
			x := c.value(v.Args[0])
			bits := uint(v.Args[0].Type.Size() * 8)
			c.steps(c.wide(x, l.signed(v)), c.con(1<<bits), s)
		}
	}
	if c.n == nil {
		c.n = f.ConstInt64(u64T, -1)
	}

	// What the words are claimed for.
	look = c.look
	enough := func(b *Block, n *Value) *Value {
		return b.NewValue2(pos, OpLeq64U, f.Config.Types.Bool, f.ConstInt64(u64T, cLoopMin), n)
	}
	last := look
	look.SetControl(enough(look, c.n))
	c.mems[look] = c.mem
	n := c.n
	for _, m := range limits {
		if m.run == 0 {
			continue
		}
		if last == look {
			last = f.NewBlock(BlockIf)
			last.Pos = pos
			look.AddEdgeTo(last)
			if again {
				// The lesser of n and cLoopWords.
				most := f.ConstInt64(u64T, cLoopWords)
				over := c.maskIn(last, most, n)
				n = last.NewValue2(pos, OpSub64, u64T, n, last.NewValue2(pos, OpAnd64, u64T, last.NewValue2(pos, OpSub64, u64T, n, most), over))
			}
		}
		n = run(m, last, n)
	}
	mem := c.mem
	if last != look {
		c.mems[last] = mem
		last.SetControl(enough(last, n))
	}
	last.AddEdgeTo(count)
	look.AddEdgeTo(rest)
	if last != look {
		last.AddEdgeTo(rest)
	}
	pre.AddEdgeTo(first)

	// The copy.
	d := count.NewValue0(pos, OpPhi, u64T)
	next := count.NewValue2(pos, OpAdd64, u64T, d, f.ConstInt64(u64T, 1))
	count.SetControl(count.NewValue2(pos, OpLess64U, f.Config.Types.Bool, d, n))
	count.Likely = BranchLikely
	// stepped is what a value that is x in the first iteration and
	// steps by s is after i, in b.
	stepped := func(b *Block, x *Value, t *types.Type, s cStride, i *Value) *Value {
		if s.zero() {
			return x
		}
		by := b.NewValue2(pos, OpMul64, u64T, i, c.strideValue(s))
		switch t.Size() {
		case 8:
			if t.IsPtrShaped() {
				return b.NewValue2(pos, OpAddPtr, t, x, by)
			}
			return b.NewValue2(pos, OpAdd64, t, x, by)
		case 4:
			return b.NewValue2(pos, OpAdd32, t, x, b.NewValue1(pos, OpTrunc64to32, t, by))
		case 2:
			return b.NewValue2(pos, OpAdd16, t, x, b.NewValue1(pos, OpTrunc64to16, t, by))
		case 1:
			return b.NewValue2(pos, OpAdd8, t, x, b.NewValue1(pos, OpTrunc64to8, t, by))
		}
		f.Fatalf("cloops: a step of %v", t)
		return nil
	}

	to := map[*Value]*Value{} // the copies of the loop's values
	of := map[*Block]*Block{h: f.NewBlock(h.Kind)}
	copies := map[*Block]bool{count: true}
	for _, b := range l.blocks {
		if b != h {
			of[b] = f.NewBlock(b.Kind)
		}
		copies[of[b]] = true
		of[b].Pos, of[b].Likely, of[b].Aux, of[b].AuxInt = b.Pos, b.Likely, b.Aux, b.AuxInt
	}
	after := map[*Value]*Value{} // the header's phis after the copy
	for _, p := range phis {
		s, ok := l.memo[p]
		if p != l.memPhi && ok && s.ok {
			x := c.at[p]
			if b := bases[p]; b != nil {
				x = b
			}
			to[p] = stepped(count, x, p.Type, s.s, d)
			after[p] = stepped(ended, c.at[p], p.Type, s.s, d)
			continue
		}
		to[p] = count.NewValue0(p.Pos, OpPhi, p.Type)
		after[p] = to[p]
	}
	for _, b := range l.blocks {
		for _, v := range b.Values {
			if to[v] != nil {
				continue
			}
			w := of[b].NewValue0(v.Pos, v.Op, v.Type)
			w.Aux, w.AuxInt = v.Aux, v.AuxInt
			to[v] = w
		}
	}
	args := func(b *Block) {
		for _, v := range b.Values {
			if v.Op == OpPhi && b == h {
				continue
			}
			w := to[v]
			for _, a := range v.Args {
				if x := to[a]; x != nil {
					a = x
				}
				w.AddArg(a)
			}
		}
	}
	for _, b := range l.blocks {
		args(b)
	}
	// The pointers that were checked, from the first of each.
	for _, m := range limits {
		for _, q := range m.also {
			if l.in[q.Block] && !(q.Op == OpPhi && q.Block == h) && to[q] != to[m.q] {
				w := to[q]
				w.reset(OpCopy)
				w.AddArg(to[m.q])
			}
		}
		if m.q.Op == OpPhi && m.q.Block == h || byQ[m.q] != m || !l.in[m.q.Block] {
			continue
		}
		if e := ends[m.q]; e != nil {
			w := to[m.q]
			w.reset(OpCopy)
			w.AddArg(e)
			continue
		}
		x, t := bases[m.q], types.Types[types.TUNSAFEPTR]
		if x == nil {
			x = c.value(m.q)
			if at := x.Block; x.Op == OpConvert && c.mems[at] != nil {
				// (What is only loaded may be anything: a
				// pointer that a repair is to let be, to bytes,
				// which C looks at anything as.)
				t = f.Config.Types.BytePtr
				x = at.NewValue2(pos, OpConvert, t, x.Args[0], c.mems[at])
			}
		}
		w := to[m.q]
		w.reset(OpCopy)
		w.AddArg(stepped(count, x, t, m.s, d))
	}

	// The edges, each where it is in the loop's blocks.
	for _, b := range l.blocks {
		nb := of[b]
		nb.Succs = make([]Edge, len(b.Succs))
		if b != h {
			nb.Preds = make([]Edge, len(b.Preds))
		}
	}
	d.AddArg(f.ConstInt64(u64T, 0))
	for _, p := range phis {
		if w := to[p]; w.Op == OpPhi && w.Block == count {
			if p == l.memPhi {
				w.AddArg(mem)
			} else {
				w.AddArg(c.at[p])
			}
		}
	}
	for _, b := range l.blocks {
		nb := of[b]
		for i, e := range b.Succs {
			switch {
			case e.b == h:
				nb.Succs[i] = Edge{count, len(count.Preds)}
				count.Preds = append(count.Preds, Edge{nb, i})
				d.AddArg(next)
				for _, p := range phis {
					if w := to[p]; w.Op == OpPhi && w.Block == count {
						a := p.Args[e.i]
						if x := to[a]; x != nil {
							a = x
						}
						w.AddArg(a)
					}
				}
			case l.in[e.b]:
				nb.Succs[i] = Edge{of[e.b], e.i}
				of[e.b].Preds[e.i] = Edge{nb, i}
			default:
				nb.Succs[i] = Edge{e.b, len(e.b.Preds)}
				e.b.Preds = append(e.b.Preds, Edge{nb, i})
				for _, v := range e.b.Values {
					if v.Op == OpPhi {
						a := v.Args[e.i]
						if x := to[a]; x != nil {
							a = x
						}
						v.AddArg(a)
					}
				}
			}
		}
		for _, x := range b.ControlValues() {
			if y := to[x]; y != nil {
				x = y
			}
			nb.AddControl(x)
		}
	}
	count.AddEdgeTo(of[h])
	count.AddEdgeTo(ended)
	if again {
		ended.AddEdgeTo(first)
		for _, p := range phis {
			c.at[p].AddArg2(p.Args[l.pre], after[p])
		}
	} else {
		ended.AddEdgeTo(rest)
	}
	for _, s := range l.sites {
		if s.drop == "" {
			// Never the call.
			b := of[s.v.Block]
			b.Kind = BlockFirst
			b.ResetControls()
			b.swapSuccessors()
			b.Likely = BranchUnknown
		}
	}
	if stay != nil {
		b := of[stayIn]
		i := 0
		if !l.in[stayIn.Succs[0].b] {
			i = 1
		}
		b.Kind = BlockFirst
		b.ResetControls()
		if i == 1 {
			b.swapSuccessors()
		}
		b.Likely = BranchUnknown
	}

	// The ways to the loop.
	for _, p := range phis {
		w := rest.NewValue0(p.Pos, OpPhi, p.Type)
		for _, e := range rest.Preds {
			switch {
			case e.b == ended:
				w.AddArg(after[p])
			case p == l.memPhi:
				w.AddArg(c.mems[e.b])
			default:
				w.AddArg(c.at[p])
			}
		}
		p.SetArg(l.pre, w)
	}
	entry.b.Succs[entry.i] = Edge{pre, 0}
	pre.Preds = append(pre.Preds, Edge{entry.b, entry.i})
	h.Preds[l.pre] = Edge{rest, 0}
	rest.Succs = append(rest.Succs, Edge{h, l.pre})
	f.invalidateCFG()

	l.join2(to, of, count, copies)
}

// same reports whether x and y, values of the loop that step, are the
// same in every iteration.
func (l *cLoop) same(x, y *Value, depth int) bool {
	x, y = l.resolve(x), l.resolve(y)
	if x == y {
		return true
	}
	if depth > 12 || !l.in[x.Block] || !l.in[y.Block] || x.Op != y.Op || x.Type.Size() != y.Type.Size() || x.AuxInt != y.AuxInt || x.Aux != y.Aux || len(x.Args) != len(y.Args) || x.Op == OpPhi {
		return false
	}
	switch x.Op {
	case OpLoad, OpConvert, OpLocalAddr, OpNilCheck:
		// (What is loaded is the same in the whole of the loop:
		// loadable.)
	default:
		if x.MemoryArg() != nil {
			return false
		}
	}
	for i, a := range x.Args {
		if !a.Type.IsMemory() && !l.same(a, y.Args[i], depth+1) {
			return false
		}
	}
	return true
}

// cLoopWords is the most iterations whose words are looked at at a time
// for a loop that may end before them.
const cLoopWords = 128

// words returns the class that the check asks the words to have, or 0 if
// it asks none.
func (s *cSite) words() int64 {
	if s.root == nil || s.root.Op == OpLocalAddr {
		return 0
	}
	switch s.v.AuxInt & 0xff {
	case CSlowConvScalar:
		return CClassScalar
	case CSlowConvUntyped:
		return 2
	case CSlowConvClaim:
		return 3
	}
	return 0
}

func sortedKeys(m map[int64]bool) []int64 {
	var keys []int64
	for k := range m {
		i := len(keys)
		keys = append(keys, k)
		for ; i > 0 && keys[i-1] > k; i-- {
			keys[i] = keys[i-1]
		}
		keys[i] = k
	}
	return keys
}

// exits returns the edges out of the loop.
func (l *cLoop) exits() (out []Edge) {
	for _, b := range l.blocks {
		for _, e := range b.Succs {
			if !l.in[e.b] {
				out = append(out, e)
			}
		}
	}
	return out
}

// signed reports whether v extends its argument with its sign.
func (l *cLoop) signed(v *Value) bool {
	switch v.Op {
	case OpSignExt32to64, OpSignExt16to64, OpSignExt8to64, OpSignExt16to32, OpSignExt8to32:
		return true
	}
	return false
}

func (c *cLoopCopy) con(x int64) *Value { return c.f.ConstInt64(c.f.Config.Types.UInt64, x) }

func (c *cLoopCopy) bin(op Op, x, y *Value) *Value {
	return c.look.NewValue2(c.pos, op, c.f.Config.Types.UInt64, x, y)
}

func (c *cLoopCopy) shift(op Op, x *Value, n int64) *Value {
	v := c.bin(op, x, c.con(n))
	v.AuxInt = 1 // less than 64
	return v
}

// maskIn returns, in b, all ones if x < y, and 0 otherwise, both
// unsigned.
func (c *cLoopCopy) maskIn(b *Block, x, y *Value) *Value {
	t := &c.f.Config.Types
	less := b.NewValue2(c.pos, OpLess64U, t.Bool, x, y)
	one := b.NewValue1(c.pos, OpZeroExt8to64, t.UInt64, b.NewValue1(c.pos, OpCvtBoolToUint8, t.UInt8, less))
	return b.NewValue2(c.pos, OpSub64, t.UInt64, c.con(0), one)
}

func (c *cLoopCopy) min(x, y *Value) *Value {
	// y ^ (x^y)&(x < y)
	return c.bin(OpXor64, y, c.bin(OpAnd64, c.bin(OpXor64, x, y), c.maskIn(c.look, x, y)))
}

// wide returns the integer x as 64 bits that are in the order of its
// values, from 0 for the least of them.
func (c *cLoopCopy) wide(x *Value, signed bool) *Value {
	b, t := c.look, c.f.Config.Types.UInt64
	size := x.Type.Size()
	if size == 8 {
		if signed {
			return c.bin(OpXor64, x, c.con(-1<<63))
		}
		return x
	}
	op := map[int64][2]Op{4: {OpZeroExt32to64, OpSignExt32to64}, 2: {OpZeroExt16to64, OpSignExt16to64}, 1: {OpZeroExt8to64, OpSignExt8to64}}[size]
	if signed {
		return c.bin(OpAdd64, b.NewValue1(c.pos, op[1], t, x), c.con(1<<(uint(size)*8-1)))
	}
	return b.NewValue1(c.pos, op[0], t, x)
}

// strideValue returns s as an integer of 64 bits.
func (c *cLoopCopy) strideValue(s cStride) *Value {
	if s.v == nil {
		return c.con(s.c)
	}
	if v := c.inv[s]; v != nil {
		return v
	}
	x := c.value(s.v)
	switch x.Type.Size() {
	case 4:
		x = c.look.NewValue1(c.pos, OpSignExt32to64, c.f.Config.Types.UInt64, x)
	case 2:
		x = c.look.NewValue1(c.pos, OpSignExt16to64, c.f.Config.Types.UInt64, x)
	case 1:
		x = c.look.NewValue1(c.pos, OpSignExt8to64, c.f.Config.Types.UInt64, x)
	}
	v := c.bin(OpAdd64, c.bin(OpMul64, x, c.con(s.k)), c.con(s.c))
	c.inv[s] = v
	return v
}

// steps makes n no more than the iterations for which a number that is
// off in the first and steps by s stays less than lim, both unsigned
// and s signed: none if off is not less.
func (c *cLoopCopy) steps(off, lim *Value, s cStride) {
	in := c.maskIn(c.look, off, lim)
	var n *Value
	switch {
	case s.zero():
		n = in
	case s.v != nil:
		// down is all ones if s is negative, and by its size, or 1
		// if it is 0: everything is room then.
		x := c.strideValue(s)
		down := c.look.NewValue2(c.pos, OpRsh64x64, c.f.Config.Types.UInt64, x, c.con(63))
		down.AuxInt = 1
		by := c.bin(OpSub64, c.bin(OpXor64, x, down), down)
		none := c.maskIn(c.look, by, c.con(1))
		by = c.bin(OpSub64, by, none)
		up := c.bin(OpSub64, c.bin(OpSub64, lim, c.con(1)), off)
		room := c.bin(OpXor64, up, c.bin(OpAnd64, c.bin(OpXor64, up, off), down))
		n = c.bin(OpAdd64, c.bin(OpDiv64u, room, by), c.con(1))
		n = c.bin(OpAnd64, c.bin(OpOr64, n, none), in)
	case s.c > cStrideMax || s.c < -cStrideMax:
		n = c.con(0)
	default:
		room, by := off, -s.c
		if s.c > 0 {
			room, by = c.bin(OpSub64, c.bin(OpSub64, lim, c.con(1)), off), s.c
		}
		if by&(by-1) == 0 {
			if by > 1 {
				room = c.shift(OpRsh64Ux64, room, log64(by))
			}
		} else {
			room = c.bin(OpDiv64u, room, c.con(by))
		}
		// (room+1 is 0 if everything is room: 2^64 steps of 1, which
		// ends nothing.)
		n = c.bin(OpAnd64, c.bin(OpAdd64, room, c.con(1)), in)
	}
	if c.n == nil {
		c.n = n
	} else {
		c.n = c.min(c.n, n)
	}
}

// cStrideMax is the most that a step that is looked at may be.
const cStrideMax = 1 << 40

// value returns what v is in the first iteration that the copy is to
// run, computed before it.
func (c *cLoopCopy) value(v *Value) *Value {
	if !c.in[v.Block] {
		return v
	}
	if x := c.at[v]; x != nil {
		return x
	}
	if r := c.resolve(v); r != v {
		x := c.value(r)
		c.at[v] = x
		return x
	}
	if v.Type.IsMemory() {
		return c.mem
	}
	if v.Op == OpPhi || v.Op == OpNilCheck {
		// One that all of its ways give the same (aff1), or a
		// pointer that is looked at where it is used.
		x := c.value(v.Args[0])
		c.at[v] = x
		return x
	}
	if v.Op == OpLoad {
		c.prove(c.guards(v.Args[0], nil))
	}
	var args []*Value
	for _, a := range v.Args {
		args = append(args, c.value(a))
	}
	x := c.look.NewValue0(v.Pos, v.Op, v.Type)
	x.Aux, x.AuxInt = v.Aux, v.AuxInt
	x.AddArgs(args...)
	c.at[v] = x
	return x
}

// test returns the block of the loop's condition, or nil: the header, or
// the first after it that has one, if there is nothing between them but
// checks (p < a+n, which checks a+n). Every iteration comes to it, before
// it leaves the loop in any other way.
func (l *cLoop) test() *Block {
	b := l.header
	for range l.blocks {
		if b.Kind == BlockIf && len(b.Succs) == 2 {
			s := l.checks[b]
			if s == nil {
				if l.in[b.Succs[0].b] == l.in[b.Succs[1].b] {
					return nil
				}
				return b
			}
			if s.join == nil {
				return nil
			}
			b = s.join
		} else if b.Kind == BlockPlain {
			b = b.Succs[0].b
		} else {
			return nil
		}
		if b == l.header || !l.in[b] {
			return nil
		}
	}
	return nil
}

// bounded reports whether condition finds one.
func (l *cLoop) bounded() bool { v, _ := l.condition(nil); return v != nil }

// condition makes n no more than the iterations that the condition in
// the loop's header lets through, if it compares a value that steps
// with one that does not change, and returns the condition: the copy
// need not look at it. nil if it does not.
func (l *cLoop) condition(c *cLoopCopy) (*Value, *Block) {
	h := l.test()
	if h == nil {
		return nil, nil
	}
	cond := h.Controls[0]
	yes := l.in[h.Succs[0].b] // the loop goes on if the condition is true
	for cond.Op == OpNot {
		cond, yes = cond.Args[0], !yes
	}
	const (
		less = iota
		leq
		neq
	)
	kind, signed := 0, false
	switch cond.Op {
	case OpLess64, OpLess32, OpLess16, OpLess8:
		kind, signed = less, true
	case OpLess64U, OpLess32U, OpLess16U, OpLess8U:
		kind = less
	case OpLeq64, OpLeq32, OpLeq16, OpLeq8:
		kind, signed = leq, true
	case OpLeq64U, OpLeq32U, OpLeq16U, OpLeq8U:
		kind = leq
	case OpNeq64, OpNeq32, OpNeq16, OpNeq8, OpNeqPtr:
		kind = neq
	case OpEq64, OpEq32, OpEq16, OpEq8, OpEqPtr:
		kind, yes = neq, !yes
	default:
		return nil, nil
	}
	x, y := cond.Args[0], cond.Args[1]
	if !yes {
		switch kind {
		case less: // !(x < y) is y <= x
			kind, x, y = leq, y, x
		case leq:
			kind, x, y = less, y, x
		default:
			return nil, nil
		}
	}
	sx, ok := l.aff(x)
	sy, ok2 := l.aff(y)
	if !ok || !ok2 || sx.v != nil || sy.v != nil || sx.zero() == sy.zero() {
		return nil, nil
	}
	if kind == neq {
		kind = less
		if sx.zero() {
			x, y, sx, sy = y, x, sy, sx
		}
		if sx.c < 0 {
			x, y, sx, sy = y, x, sy, sx
		}
	}
	if sx.c <= 0 && sy.c >= 0 {
		return nil, nil
	}
	if c == nil {
		return cond, h
	}
	int64Of := func(v *Value) *Value {
		v = c.value(v)
		if v.Type.IsPtrShaped() {
			v = c.look.NewValue2(c.pos, OpConvert, c.f.Config.Types.Uintptr, v, c.mem)
		}
		return c.wide(v, signed)
	}
	var off, lim *Value
	if sx.c > 0 {
		// x goes up to y.
		off, lim = int64Of(x), int64Of(y)
	} else {
		// y goes down to x: the same from the other end.
		off, lim = c.bin(OpXor64, int64Of(y), c.con(-1)), c.bin(OpXor64, int64Of(x), c.con(-1))
		sx.c = -sy.c
	}
	if kind == leq {
		lim = c.bin(OpAdd64, lim, c.con(1))
	}
	c.steps(off, lim, sx)
	return cond, h
}

// join2 makes the values of the loop that are used after it what they
// are on each of the ways there, from the loop and from the copy: to and
// of have the copies of its values and blocks, and count is the copy of
// the header's phis.
func (l *cLoop) join2(to map[*Value]*Value, of map[*Block]*Block, count *Block, copies map[*Block]bool) {
	f := l.f
	type use struct {
		v *Value
		b *Block // whose control i is, if v is nil
		i int
	}
	uses := map[*Value][]use{}
	var order []*Value
	add := func(a *Value, u use) {
		if uses[a] == nil {
			order = append(order, a)
		}
		uses[a] = append(uses[a], u)
	}
	for _, b := range f.Blocks {
		if l.in[b] || copies[b] {
			continue
		}
		for _, v := range b.Values {
			for i, a := range v.Args {
				if to[a] == nil {
					continue
				}
				if v.Op == OpPhi && (l.in[b.Preds[i].b] || copies[b.Preds[i].b]) {
					continue
				}
				add(a, use{v, b, i})
			}
		}
		for i, a := range b.ControlValues() {
			if to[a] != nil {
				add(a, use{nil, b, i})
			}
		}
	}
	for _, a := range order {
		memo := map[*Block]*Value{}
		var phis []*Value
		var end, start func(b *Block) *Value
		end = func(b *Block) *Value {
			switch {
			case l.in[b]:
				return a
			case copies[b]:
				return to[a]
			}
			return start(b)
		}
		start = func(b *Block) *Value {
			if v := memo[b]; v != nil {
				return v
			}
			switch len(b.Preds) {
			case 0:
				f.Fatalf("cloops: %v is used where it is not", a)
			case 1:
				v := end(b.Preds[0].b)
				memo[b] = v
				return v
			}
			p := b.NewValue0(a.Pos, OpPhi, a.Type)
			memo[b] = p
			phis = append(phis, p)
			for _, e := range b.Preds {
				p.AddArg(end(e.b))
			}
			return p
		}
		for _, u := range uses[a] {
			switch {
			case u.v == nil:
				u.b.ReplaceControl(u.i, start(u.b))
			case u.v.Op == OpPhi:
				u.v.SetArg(u.i, end(u.b.Preds[u.i].b))
			default:
				u.v.SetArg(u.i, start(u.b))
			}
		}
		for changed := true; changed; {
			changed = false
			for _, p := range phis {
				if p.Op == OpPhi && phielimValue(p) {
					changed = true
				}
			}
		}
	}
}
