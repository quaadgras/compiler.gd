// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package consteval evaluates, while compiling, the calls whose
// arguments are constants and whose functions have no effect but
// their result, and puts the result in their place.
//
// Whether a function has an effect is not asked of the function: the
// call is run by an interpreter of the compiler's syntax trees, which
// gives up (and leaves the call as it is) at anything that reaches
// outside of the call, such as a package's variable, a function
// without a body, a channel or a pointer made with unsafe, at
// anything that it does not do, at a panic, and when the call has
// taken too many steps. What a call does to the memory that it made
// itself is nobody else's business, so a function may fill a buffer
// and loop over it.
//
// The interpreter computes as the target does: integers have the
// target's sizes and wrap, and a float32 is rounded after each
// operation. Where Go leaves a result to the implementation (how
// much room append makes, whether x*y+z is fused, a float converted
// to an integer that cannot hold it) it either picks one that is
// allowed or gives up.
//
// A function marked //go:noinline is never evaluated, and no call in
// the body of a testing.B.Loop loop is.
package consteval

import (
	"fmt"
	"go/constant"
	"math"

	"cmd/compile/internal/base"
	"cmd/compile/internal/bloop"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/noder"
	"cmd/compile/internal/types"
)

// A body is a function that the interpreter can call.
type body struct {
	fn      *ir.Func // has the body; not the function itself if that is imported
	params  []*ir.Name
	results []*ir.Name
}

// The state of the evaluator for one compilation.
type state struct {
	bodies map[*ir.Func]*body // nil for a function that has none to run
	bad    map[*ir.Func]bool  // functions that an evaluation gave up on for good
	steps  int64              // left for the calls that are given up on
}

const (
	// callSteps bounds one call's evaluation, and packageSteps what
	// a package's compilation spends on the calls that it then
	// leaves for run time.
	callSteps    = 1 << 20
	packageSteps = 1 << 24
)

func stateOf(gd *base.Invocation) *state {
	st, _ := gd.ConstEval.(*state)
	if st == nil {
		st = &state{
			bodies: make(map[*ir.Func]*body),
			bad:    make(map[*ir.Func]bool),
			steps:  packageSteps,
		}
		gd.ConstEval = st
	}
	return st
}

func (st *state) body(gd *base.Invocation, fn *ir.Func) *body {
	if b, ok := st.bodies[fn]; ok {
		return b
	}
	var b *body
	defer func() { st.bodies[fn] = b }()

	if fn.Pragma&(ir.Noinline|ir.CgoUnsafeArgs|ir.UintptrKeepAlive|ir.UintptrEscapes) != 0 ||
		fn.OClosure != nil || len(fn.ClosureVars) != 0 || fn.Wrapper() ||
		fn.Type().HasShape() || fn.Nname == nil || ir.IsIntrinsicSym(gd, fn.Sym()) {
		return nil
	}
	src := fn
	if fn.Nname.Defn == nil {
		src = noder.BodyForEval(gd, fn)
		if src == nil {
			return nil
		}
	}
	if len(src.Body) == 0 {
		return nil
	}
	nb := &body{fn: src}
	for _, name := range src.Dcl {
		switch name.Class {
		case ir.PPARAM:
			nb.params = append(nb.params, name)
		case ir.PPARAMOUT:
			nb.results = append(nb.results, name)
		}
	}
	sig := fn.Type()
	if len(nb.params) != len(sig.RecvParams()) || len(nb.results) != sig.NumResults() {
		return nil
	}
	b = nb
	return b
}

// Enabled reports whether calls are evaluated in this compilation.
func Enabled(gd *base.Invocation) bool {
	return gd.Debug.ConstEval != 0 && gd.Flag.LowerL != 0 && gd.Flag.N == 0 &&
		gd.Flag.Cfg.CoverageInfo == nil && !gd.Flag.CompilingRuntime
}

// Package replaces the calls of the package that can be evaluated by
// their results. It runs before inlining.
func Package(gd *base.Invocation, pkg *ir.Package) {
	if !Enabled(gd) {
		return
	}
	for _, fn := range pkg.Funcs {
		fo := &folder{gd: gd, st: stateOf(gd), fn: fn, stmts: make(map[ir.Node]bool), defLoop: make(map[*ir.Name]ir.Node),
			pos: make(map[ir.Node]stmtPos), stores: make(map[*ir.Name][]ir.Node)}
		ir.WithFunc(gd, fn, func() {
			fo.mark(fn.Body)
			ir.EditChildren(fn, fo.edit)
		})
	}
}

type folder struct {
	gd    *base.Invocation
	st    *state
	fn    *ir.Func
	stmts map[ir.Node]bool  // the nodes that are statements, whose values nothing uses
	temps map[*ir.Name]bool // the temporaries of the expression that is tried

	// For the variables that an expression may read (see local).
	inits   map[*ir.Name]ir.Node   // of the expression that is tried: what they hold
	loop    ir.Node                // the innermost loop around the node that is visited
	defLoop map[*ir.Name]ir.Node   // the innermost loop around each declaration
	uses    map[*ir.Name]int       // how many times each is read or has its address taken
	jumps   bool                   // whether the function has a goto
	cur     ir.Node                // the statement that is visited
	pos     map[ir.Node]stmtPos    // where each statement that was reached is
	stores  map[*ir.Name][]ir.Node // the assignments to each variable, or to parts of it, that were reached
	prelude []ir.Node              // of the expression that is tried: the assignments to run first
	zeroed  map[*ir.Name]bool      // of the expression that is tried: the variables that they fill
	ro      *ir.ReassignOracle     // what of the function is assigned again, once it is asked
}

// A stmtPos is the place of a statement: the list that it is in, by
// its first statement, and its index there.
type stmtPos struct {
	list ir.Node
	i    int
}

// baseVar returns the variable that the addressable expression n is, or
// is a part of, if n has no pointer to follow and no index to compute.
func baseVar(n ir.Node) *ir.Name {
	for {
		switch x := n.(type) {
		case *ir.Name:
			return x
		case *ir.SelectorExpr:
			if x.Op() != ir.ODOT {
				return nil
			}
			n = x.X
		case *ir.IndexExpr:
			if !x.X.Type().IsArray() || x.Index.Op() != ir.OLITERAL {
				return nil
			}
			n = x.X
		case *ir.ParenExpr:
			n = x.X
		default:
			return nil
		}
	}
}

// declared notes the loop that the variable that s declares is in.
func (fo *folder) declared(s ir.Node) {
	if as, ok := s.(*ir.AssignStmt); ok && as.Def {
		if name, ok := as.X.(*ir.Name); ok && name.Defn == as {
			if _, ok := fo.defLoop[name]; !ok {
				fo.defLoop[name] = fo.loop
			}
		}
	}
}

// filled reports whether name is a variable of the third kind of
// local, and adds its assignments to the prelude if it is.
func (fo *folder) filled(name *ir.Name) bool {
	st := fo.stores[name]
	at, ok := fo.pos[fo.cur]
	uses := fo.uses[name]
	if as, ok := name.Defn.(*ir.AssignStmt); ok && len(st) > 0 && st[0] == ir.Node(as) {
		uses++ // the declaration is the first of them, and was not counted
	}
	if len(st) == 0 || !ok || fo.jumps || uses != len(st)+1 {
		return false
	}
	for i, s := range st {
		as := s.(*ir.AssignStmt)
		p := fo.pos[s]
		if p.list != at.list || p.i >= at.i || i == 0 && as.X != ir.Node(name) {
			return false
		}
	}
	fo.zeroed[name] = true
	for _, s := range st {
		if y := s.(*ir.AssignStmt).Y; y != nil && !fo.evaluable(y) {
			delete(fo.zeroed, name)
			return false
		}
	}
	fo.prelude = append(fo.prelude, st...)
	return true
}

// count fills fo.uses.
func (fo *folder) count() {
	fo.uses = make(map[*ir.Name]int)
	ir.VisitList(fo.fn.Body, func(n ir.Node) {
		switch n := n.(type) {
		case *ir.Name:
			fo.uses[n]++
		case *ir.AssignStmt:
			if name, ok := n.X.(*ir.Name); ok && name.Defn == n {
				fo.uses[name]--
			}
		case *ir.Decl:
			fo.uses[n.X]--
		case *ir.ClosureExpr:
			for _, v := range n.Func.ClosureVars {
				if v.Outer != nil {
					fo.uses[v.Outer] += 2
				}
			}
		case *ir.BranchStmt:
			if n.Op() == ir.OGOTO {
				fo.jumps = true
			}
		}
	})
}

// local reports whether the expression that is tried may read the
// variable name, or take its address if addr is set, as if it held
// what its declaration gave it. It does if nothing else can have
// changed it:
//
//   - nothing assigns to it or takes its address, and its value has
//     no pointer for something else to store through; or
//   - the expression is all that uses it, and runs at most once each
//     time the declaration does; or
//   - the expression is all that uses it but for assignments of
//     constants to it and to its parts, the first of them to all of
//     it, which are before the expression's statement in the list
//     that it is in: it then holds what they give it. (It is what
//     cmd/cc makes of a compound literal.)
func (fo *folder) local(name *ir.Name, addr bool) bool {
	if _, ok := fo.inits[name]; ok {
		return true
	}
	if fo.zeroed[name] {
		return true
	}
	if name.Class != ir.PAUTO || name.IsClosureVar() || name.Curfn != fo.fn {
		return false
	}
	if fo.uses == nil {
		fo.count()
	}
	if fo.filled(name) {
		return true
	}
	as, ok := name.Defn.(*ir.AssignStmt)
	if !ok || as.Op() != ir.OAS || as.X != name || as.Y == nil {
		return false
	}
	loop, seen := fo.defLoop[name]
	once := seen && loop == fo.loop && !fo.jumps && fo.uses[name] == 1
	constant := !addr && !name.Addrtaken() && !fo.reassigned(name)
	if constant && !plain(name.Type()) {
		call, ok := as.Y.(*ir.CallExpr)
		constant = ok && call.Op() == ir.OCALLFUNC && staticTypeOf(fo.gd, call) != nil
	}
	if !once && !constant {
		return false
	}
	fo.inits[name] = nil // while its value is looked at
	if !fo.evaluable(as.Y) {
		delete(fo.inits, name)
		return false
	}
	fo.inits[name] = as.Y
	return true
}

// reassigned is ir.Reassigned of a variable of the function, with one
// walk of the function for all of them. What was folded since that walk
// took assignments away and gave the function's variables none: a
// variable that the walk found assigned again may no longer be, and is
// only not read as a constant.
func (fo *folder) reassigned(name *ir.Name) bool {
	if fo.ro == nil {
		fo.ro = &ir.ReassignOracle{}
		fo.ro.Init(fo.fn)
	}
	return fo.ro.Reassigned(name)
}

func (fo *folder) mark(list ir.Nodes) {
	for i, n := range list {
		fo.stmts[n] = true
		fo.pos[n] = stmtPos{list[0], i}
		if as, ok := n.(*ir.AssignStmt); ok && as.Op() == ir.OAS {
			// With no value, it gives the variable its zero value.
			if name := baseVar(as.X); name != nil && name.Class == ir.PAUTO && (as.Y != nil || as.X == ir.Node(name)) {
				fo.stores[name] = append(fo.stores[name], n)
			}
		}
	}
}

func (fo *folder) edit(n ir.Node) ir.Node {
	if n == nil {
		return n
	}
	// The statements of an init are part of the statement that it is in.
	for _, s := range n.Init() {
		fo.stmts[s] = true
	}
	fo.declared(n)
	outer, cur := fo.loop, fo.cur
	defer func() { fo.loop, fo.cur = outer, cur }()
	if _, ok := fo.pos[n]; ok {
		fo.cur = n
	}
	switch n.(type) {
	case *ir.ForStmt, *ir.RangeStmt:
		// What the loop's init declares is declared once.
		for _, s := range n.Init() {
			fo.declared(s)
		}
		fo.loop = n
	}
	switch n := n.(type) {
	case *ir.BlockStmt:
		fo.mark(n.List)
	case *ir.IfStmt:
		fo.mark(n.Body)
		fo.mark(n.Else)
	case *ir.ForStmt:
		if bloop.IsTestingBLoop(n) {
			return n // what a benchmark's loop calls is what it measures
		}
		fo.mark(n.Body)
		if n.Post != nil {
			fo.stmts[n.Post] = true
		}
	case *ir.RangeStmt:
		fo.mark(n.Body)
	case *ir.CaseClause:
		fo.mark(n.Body)
	case *ir.CommClause:
		fo.mark(n.Body)
		if n.Comm != nil {
			fo.stmts[n.Comm] = true
		}
	case *ir.GoDeferStmt:
		fo.stmts[n.Call] = true
	}
	ir.EditChildren(n, fo.edit)
	switch n.Op() {
	case ir.OCALLFUNC, ir.OCALLINTER:
		if fo.stmts[n] {
			break
		}
		fallthrough
	case ir.ODOT, ir.OLEN, ir.OINDEX:
		// A field, a length or an element of what a call returns is
		// a result as the call's is.
		if lit := fo.try(n); lit != nil {
			return lit
		}
	}
	return n
}

// evaluable reports whether the expression n is worth giving to the
// interpreter: it is made of constants, and of calls of them.
func (fo *folder) evaluable(n ir.Node) bool {
	if n == nil {
		return true
	}
	all := func(list ir.Nodes) bool {
		for _, e := range list {
			if !fo.evaluable(e) {
				return false
			}
		}
		return true
	}
	// The receiver of a call of an interface's method is in a
	// temporary, which the call's init sets.
	for _, s := range n.Init() {
		as, ok := s.(*ir.AssignStmt)
		if !ok || as.Op() != ir.OAS || as.Y == nil {
			return false
		}
		name, ok := as.X.(*ir.Name)
		if !ok || !name.AutoTemp() || fo.temps[name] || !fo.evaluable(as.Y) {
			return false
		}
		for _, d := range as.Init() {
			if d, ok := d.(*ir.Decl); !ok || d.X != name {
				return false
			}
		}
		fo.temps[name] = true
	}
	switch n.Op() {
	case ir.ONAME:
		n := n.(*ir.Name)
		return fo.temps[n] || fo.local(n, false)
	case ir.OADDR:
		name := baseVar(n.(*ir.AddrExpr).X)
		return name != nil && fo.local(name, true)
	case ir.OPTRLIT:
		return fo.evaluable(n.(*ir.AddrExpr).X)
	case ir.OLITERAL, ir.ONIL, ir.OTYPE:
		return true
	case ir.OCONV, ir.OCONVNOP, ir.OSTR2BYTES, ir.OSTR2RUNES, ir.OCONVIFACE:
		return fo.evaluable(n.(*ir.ConvExpr).X)
	case ir.OPAREN:
		return fo.evaluable(n.(*ir.ParenExpr).X)
	case ir.OSLICELIT, ir.OARRAYLIT, ir.OSTRUCTLIT:
		return all(n.(*ir.CompLitExpr).List)
	case ir.OKEY:
		n := n.(*ir.KeyExpr)
		return fo.evaluable(n.Key) && fo.evaluable(n.Value)
	case ir.OSTRUCTKEY:
		return fo.evaluable(n.(*ir.StructKeyExpr).Value)
	case ir.ODOT:
		return fo.evaluable(n.(*ir.SelectorExpr).X)
	case ir.OLEN:
		return fo.evaluable(n.(*ir.UnaryExpr).X)
	case ir.OINDEX:
		n := n.(*ir.IndexExpr)
		return fo.evaluable(n.X) && fo.evaluable(n.Index)
	case ir.OCALLFUNC:
		n := n.(*ir.CallExpr)
		name := ir.StaticCalleeName(n.Fun)
		if name == nil || name.Func == nil || n.NoInline || fo.st.bad[name.Func] {
			return false
		}
		return staticTypeOf(fo.gd, n) != nil || all(n.Args)
	case ir.OCALLINTER:
		n := n.(*ir.CallExpr)
		sel, ok := n.Fun.(*ir.SelectorExpr)
		return ok && !n.NoInline && fo.evaluable(sel.X) && all(n.Args)
	}
	return false
}

// hasCall reports whether there is a call in the expression n.
func hasCall(n ir.Node) bool {
	return ir.Any(n, func(n ir.Node) bool { return n.Op() == ir.OCALLFUNC || n.Op() == ir.OCALLINTER })
}

// try returns the literal that the expression n evaluates to, or nil.
func (fo *folder) try(n ir.Node) (lit ir.Node) {
	gd := fo.gd
	st := fo.st
	t := n.Type()
	if t == nil || !plain(t) || st.steps <= 0 {
		return nil
	}
	var fn *ir.Func // the function that is called, if it is known
	if call, ok := n.(*ir.CallExpr); ok {
		if call.Op() == ir.OCALLFUNC {
			name := ir.StaticCalleeName(call.Fun)
			if name == nil || name.Func == nil {
				return nil
			}
			fn = name.Func
			if fn.Pragma&ir.Noinline != 0 {
				return nil
			}
		}
	} else if !hasCall(n) {
		return nil
	}
	fo.temps = make(map[*ir.Name]bool)
	fo.inits = make(map[*ir.Name]ir.Node)
	fo.zeroed = make(map[*ir.Name]bool)
	fo.prelude = nil
	if !fo.evaluable(n) {
		return nil
	}

	in := &interp{gd: gd, st: st, steps: callSteps}
	defer func() {
		used := callSteps - in.steps
		if lit != nil {
			if gd.Debug.ConstEval >= 2 {
				gd.WarnfAt(n.Pos(), "consteval: %v = %v (%d steps)", n, lit, used)
			}
			return
		}
		st.steps -= used
		e := recover()
		why := ""
		switch e := e.(type) {
		case nil:
			why = "result"
		case *abort:
			if e.poison && fn != nil {
				st.bad[fn] = true
			}
			why = e.why
			if e.n != nil && e.n.Pos().IsKnown() {
				why += " at " + ir.Line(gd, e.n)
			}
		default:
			if gd.Debug.ConstEval >= 3 {
				panic(e)
			}
			// A value was not what its type says: the interpreter is wrong
			// about this function.
			if fn != nil {
				st.bad[fn] = true
			}
			why = fmt.Sprint("internal error: ", e)
		}
		if gd.Debug.ConstEval >= 2 {
			gd.WarnfAt(n.Pos(), "consteval: %v not evaluated: %s (%d steps)", n, why, used)
		}
	}()
	f := &frame{vars: make(map[*ir.Name][]value), inits: fo.inits, zeroed: fo.zeroed}
	for _, s := range fo.prelude {
		// Not its init, which declares.
		as := s.(*ir.AssignStmt)
		r := in.addr(f, as.X)
		if as.Y == nil {
			in.store(as, r, in.zero(as, as.X.Type()))
		} else {
			in.store(as, r, in.eval(f, as.Y))
		}
	}
	lit = in.result(n, t, in.eval(f, n))
	if lit != nil && len(fo.temps) != 0 {
		// The temporaries go with the expression: nothing else may read them.
		uses := func(n ir.Node) (c int) {
			ir.Visit(n, func(n ir.Node) {
				if name, ok := n.(*ir.Name); ok && fo.temps[name] {
					c++
				}
			})
			return c
		}
		all := 0
		for _, s := range fo.fn.Body {
			all += uses(s)
		}
		if all != uses(n) {
			return nil
		}
	}
	return lit
}

// plain reports whether a value of type t is made of numbers,
// booleans and strings only, so that a literal can say it.
func plain(t *types.Type) bool {
	switch {
	case t.IsUntyped():
		return false
	case t.IsInteger(), t.IsFloat(), t.IsBoolean(), t.IsString():
		return true
	case t.IsArray():
		return plain(t.Elem())
	case t.IsStruct():
		for _, f := range t.Fields() {
			if !plain(f.Type) {
				return false
			}
		}
		return true
	}
	return false
}

// maxLeaves bounds the numbers, booleans and strings of a literal
// that takes the place of a call.
const maxLeaves = 1 << 12

// result returns the literal of type t for v, or nil if there is none.
func (in *interp) result(call ir.Node, t *types.Type, v value) ir.Node {
	leaves := 0
	var lit func(t *types.Type, v value) ir.Node
	lit = func(t *types.Type, v value) ir.Node {
		if leaves++; leaves > maxLeaves {
			return nil
		}
		var c constant.Value
		switch v := v.(type) {
		case bool:
			c = constant.MakeBool(v)
		case string:
			c = constant.MakeString(v)
		case int64:
			if !t.IsInteger() {
				return nil
			}
			if t.IsSigned() {
				c = constant.MakeInt64(v)
			} else {
				c = constant.MakeUint64(uint64(v))
			}
		case float64:
			// A constant is neither an infinity, a NaN nor a negative zero.
			if math.IsInf(v, 0) || v != v || v == 0 && math.Signbit(v) {
				return nil
			}
			c = constant.MakeFloat64(v)
		case *agg:
			var list []ir.Node
			op := ir.OARRAYLIT
			if t.IsStruct() {
				op = ir.OSTRUCTLIT
			}
			for i, e := range v.e {
				if op == ir.OARRAYLIT {
					el := lit(t.Elem(), e)
					if el == nil {
						return nil
					}
					list = append(list, el)
					continue
				}
				f := t.Field(i)
				el := lit(f.Type, e)
				if el == nil {
					return nil
				}
				if f.Sym == nil || f.Sym.IsBlank() {
					// A literal cannot say it, and it has no need to if it is zero.
					if !in.equal(call, e, in.zero(call, f.Type)) {
						return nil
					}
					continue
				}
				kv := ir.NewStructKeyExpr(in.gd, call.Pos(), f, el)
				kv.SetType(f.Type)
				kv.SetTypecheck(1)
				list = append(list, kv)
			}
			n := ir.NewCompLitExpr(in.gd, call.Pos(), op, t, list)
			n.SetTypecheck(1)
			return n
		default:
			return nil
		}
		return ir.NewBasicLit(in.gd, call.Pos(), t, c)
	}
	return lit(t, v)
}
