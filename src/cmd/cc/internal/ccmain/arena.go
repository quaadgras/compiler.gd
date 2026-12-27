// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"reflect"
)

// A program may have an allocator of its own before malloc: it cuts one
// block into slots, which it keeps in a list, and gives malloc's memory
// where the list is empty (SQLite's lookaside and its page cache):
//
//	p = block;
//	for (i = 0; i < n; i++) { p->next = a->list; a->list = p; p = (S *)((char *)p + size); }
//	...
//	if ((p = a->list) != 0) { a->list = p->next; return p; }
//	return malloc(size);
//
// A slot that is given back and given out again is another object at the
// address of the last, which nothing knows of: a pointer to the last is one
// to the new. That is what the checks of malloc's memory find, and what an
// allocator like this hides from them; and where the slot has another type
// the runtime has to stop the world to take such pointers away
// (runtime/crepair.go).
//
// Or it puts one object after another in a block that grows, if it has one,
// and allocates each by itself if not (SQLite's sorter):
//
//	if (a->mem) { p = (T *)&a->mem[a->used]; a->used += size; }
//	else p = malloc(size);
//
// So the arena gets no slots: n is 0. And a block is not allocated: a->mem
// is null. An arena is changed only if each place that takes from the list
// looks whether it is empty, and calls something that allocates if so.
//
// That does not say that the program does the same without it. It may walk
// over the objects that are in its block, use n for something else after the
// loop, or take a list that is empty after it was filled for a failure: C
// that is correct, and that gives another answer. Nothing here finds that
// out, so it is only done for a file that asks for it, by the macro
// C23_NO_ARENAS (#define in the file, or in one that includes the
// program's): whoever sets it says that the program does not mind. Nothing
// about safety depends on that being so: a program that does mind is checked
// as any other.

// noArenasMacro is the macro that a file asks for it by. What it is at the
// file's end counts.
const noArenasMacro = "C23_NO_ARENAS"

// dropArenas takes the slots of the unit's arenas away.
func (u *unit) dropArenas() {
	if target.ilp32() {
		return
	}
	a := &arenas{fns: map[*symbol]*funcDecl{}}
	var fills []*arenaFill
	for _, f := range u.funcs {
		a.fns[f.sym] = f
		fills = append(fills, findFills(f)...)
	}
	a.dropBumps(u)
	if len(fills) == 0 {
		return
	}
	lists := map[any]*arenaList{}
	for _, l := range fills {
		if lists[l.list] == nil {
			lists[l.list] = &arenaList{next: l.next}
		}
		if lists[l.list].next != l.next {
			lists[l.list].bad = true
		}
		lists[l.list].fills = append(lists[l.list].fills, l)
	}
	a.lists = lists
	for _, f := range u.funcs {
		a.uses(f)
	}
	for _, l := range fills {
		if s := lists[l.list]; !s.bad && s.pops > 0 {
			l.drop()
		}
	}
}

// An arenaFill is a loop that puts slots in a list.
type arenaFill struct {
	f    *funcDecl
	in   []stmt // the block that has the loop, and where
	at   int
	list any // *field or *symbol
	next *field
	n    *varRef // how many
	do   bool    // it is a do statement
}

type arenaList struct {
	next  *field
	fills []*arenaFill
	pops  int
	bad   bool
}

type arenas struct {
	fns   map[*symbol]*funcDecl
	lists map[any]*arenaList
}

// drop makes the loop one of no slots.
func (l *arenaFill) drop() {
	if l.do {
		l.in[l.at] = &emptyStmt{}
		return
	}
	zero := &exprStmt{&assign{node{l.n.t, l.n.p}, "=", &varRef{node{l.n.t, l.n.p}, l.n.sym}, &intConst{node{l.n.t, l.n.p}, 0}, l.n.t}}
	l.in[l.at] = &block{list: []stmt{zero, l.in[l.at]}}
}

// bare is x without conversions between pointers, or between integers.
func bare(x expr) expr {
	for {
		switch e := x.(type) {
		case *cast:
			if e.t.isPtr() && e.x.ty().isPtr() || e.t.isInteger() && e.x.ty().isInteger() {
				x = e.x
				continue
			}
		case *addrOf:
			if d, ok := e.x.(*deref); ok {
				x = d.x
				continue
			}
		}
		return x
	}
}

func bareVar(x expr) *symbol {
	if r, ok := bare(x).(*varRef); ok && r.sym.kind == symVar {
		return r.sym
	}
	return nil
}

// listOf is the list whose head x is: a member or a static variable.
func listOf(x expr) any {
	switch e := bare(x).(type) {
	case *member:
		if e.f.bits < 0 && e.t.isPtr() {
			return e.f
		}
	case *varRef:
		if e.sym.kind == symVar && e.sym.global && e.t.isPtr() {
			return e.sym
		}
	}
	return nil
}

// arrow is p and f if x is p->f.
func arrow(x expr) (expr, *field) {
	if m, ok := bare(x).(*member); ok {
		if d, ok := m.x.(*deref); ok {
			return d.x, m.f
		}
	}
	return nil, nil
}

func isZero(x expr) bool {
	for {
		c, ok := x.(*cast)
		if !ok {
			break
		}
		x = c.x
	}
	k, ok := x.(*intConst)
	return ok && k.v == 0
}

// treeWalk calls f for each statement and expression in n, with what it is
// in, from the outermost.
func treeWalk(n any, f func(n any, in []any)) {
	w := &treeWalker{f: f, seen: map[any]bool{}}
	w.node(n)
}

type treeWalker struct {
	f    func(n any, in []any)
	in   []any
	seen map[any]bool
}

func (w *treeWalker) node(n any) {
	v := reflect.ValueOf(n)
	if v.Kind() != reflect.Pointer || v.IsNil() || w.seen[n] {
		return
	}
	switch n := n.(type) {
	case *varRef, *intConst:
		// (Many, and with nothing in them.)
		w.f(n, w.in)
		return
	case *label, *ctype, *field, *nestedFuncStmt:
		return
	case *symbol:
		w.seen[n] = true
		if n.init == nil {
			return
		}
		w.in = append(w.in, n)
		if n.init.scalar != nil {
			w.node(n.init.scalar)
		}
		for i := range n.init.items {
			if x := n.init.items[i].x; x != nil {
				w.node(x)
			}
		}
		w.in = w.in[:len(w.in)-1]
		return
	}
	w.seen[n] = true
	w.f(n, w.in)
	w.in = append(w.in, n)
	w.fields(v.Elem())
	w.in = w.in[:len(w.in)-1]
}

func (w *treeWalker) fields(v reflect.Value) {
	for i := range v.NumField() {
		w.field(v.Field(i))
	}
}

func (w *treeWalker) field(f reflect.Value) {
	switch f.Kind() {
	case reflect.Interface:
		switch f.Type() {
		case headerExpr:
			if x := *(*expr)(f.Addr().UnsafePointer()); x != nil {
				w.node(x)
			}
		case headerStmt:
			if x := *(*stmt)(f.Addr().UnsafePointer()); x != nil {
				w.node(x)
			}
		}
	case reflect.Slice:
		for i := range f.Len() {
			w.field(f.Index(i))
		}
	case reflect.Struct:
		w.fields(f)
	case reflect.Pointer:
		if f.IsNil() {
			return
		}
		switch p := f.UnsafePointer(); f.Type() {
		case reflect.TypeFor[*block]():
			w.node((*block)(p))
		case reflect.TypeFor[*symbol]():
			w.node((*symbol)(p))
		case reflect.TypeFor[*caseStmt]():
			w.node((*caseStmt)(p))
		}
	}
}

// findFills finds the loops of f that fill arenas.
func findFills(f *funcDecl) (fills []*arenaFill) {
	treeWalk(f.body, func(n any, in []any) {
		b, ok := n.(*block)
		if !ok {
			return
		}
		for i, s := range b.list {
			l := &arenaFill{f: f, in: b.list, at: i}
			var body stmt
			switch s := s.(type) {
			case *forStmt:
				// for (i = 0; i < n; i++)
				c, ok := s.c.(*binary)
				if !ok || c.op != "<" {
					continue
				}
				v := bareVar(c.x)
				l.n, _ = bare(c.y).(*varRef)
				p, ok := s.post.(*incDec)
				if v == nil || !ok || p.op != "++" || bareVar(p.x) != v || !startsAtZero(s.init, v) {
					continue
				}
				body = s.body
			case *doStmt:
				// do ... while (--n), and n is not used again.
				c, ok := s.c.(*incDec)
				if !ok || c.op != "--" || c.post {
					continue
				}
				l.n, _ = bare(c.x).(*varRef)
				body, l.do = s.body, true
			default:
				continue
			}
			if l.n == nil || l.n.sym.kind != symVar || l.n.sym.global || l.n.sym.addr || !l.n.t.isInteger() {
				continue
			}
			if l.do && readsOf(f, l.n.sym) != 1 {
				continue
			}
			if l.fills(body) {
				fills = append(fills, l)
			}
		}
	})
	return fills
}

func startsAtZero(s stmt, v *symbol) bool {
	switch s := s.(type) {
	case *exprStmt:
		a, ok := s.x.(*assign)
		return ok && a.op == "=" && bareVar(a.x) == v && isZero(a.y)
	case *declStmt:
		return len(s.syms) == 1 && s.syms[0] == v && v.init != nil && v.init.scalar != nil && isZero(v.init.scalar)
	}
	return false
}

// readsOf is how often f names v, but where it is assigned.
func readsOf(f *funcDecl, v *symbol) int {
	n := 0
	treeWalk(f.body, func(x any, in []any) {
		r, ok := x.(*varRef)
		if !ok || r.sym != v {
			return
		}
		if a, ok := in[len(in)-1].(*assign); ok && a.op == "=" && a.x == expr(r) {
			return
		}
		n++
	})
	return n
}

// fills reports whether the body of a loop puts a slot in a list and goes
// on to the next, by a number of bytes, and does nothing else but to store
// in the slot.
func (l *arenaFill) fills(body stmt) bool {
	b, ok := body.(*block)
	if !ok {
		return false
	}
	var slot *symbol
	pushed := false
	from := map[*symbol]*symbol{} // what a variable is set to in the loop: an address from another
	stepped := map[*symbol]bool{}
	set := func(v *symbol, x expr) bool {
		// v = (S *)((char *)w + n)
		e, ok := bare(x).(*binary)
		if !ok || e.op != "+" || !e.x.ty().isPtr() || !byteElem(e.x.ty().elem) {
			return false
		}
		w := bareVar(e.x)
		if w == nil || w.global {
			return false
		}
		if w == v {
			stepped[v] = true
		} else {
			from[v] = w
		}
		return true
	}
	for _, s := range b.list {
		switch s := s.(type) {
		case *emptyStmt:
			continue
		case *declStmt:
			for _, v := range s.syms {
				if v.init == nil || v.init.scalar == nil || !v.t.isPtr() || !set(v, v.init.scalar) {
					return false
				}
			}
			continue
		case *exprStmt:
			if isPlain(s.x) {
				continue
			}
			a, ok := s.x.(*assign)
			if !ok || !isPlain(a.y) {
				return false
			}
			if v := bareVar(a.x); v != nil && !v.global {
				if a.op == "+=" && v.t.isPtr() && byteElem(v.t.elem) {
					stepped[v] = true
					continue
				}
				if a.op != "=" || !set(v, a.y) {
					return false
				}
				continue
			}
			if a.op != "=" {
				return false
			}
			if v := bareVar(a.y); v != nil && slot == v && l.list != nil && listOf(a.x) == l.list {
				// list = p
				pushed = true
				continue
			}
			p, f := slotOf(a.x)
			if p == nil {
				return false
			}
			if q, _ := arrow(a.x); q != nil && !pushed {
				if h := listOf(a.y); h != nil && f.t.isPtr() && h != any(f) {
					// p->next = list
					if slot != nil && l.list != nil {
						return false
					}
					slot, l.list, l.next = p, h, f
				}
			}
			continue
		}
		return false
	}
	return pushed && (stepped[slot] || from[slot] != nil && stepped[from[slot]])
}

// slotOf is p and the member that is stored in if x is p->f, or p->f.g.
func slotOf(x expr) (*symbol, *field) {
	for {
		m, ok := x.(*member)
		if !ok {
			return nil, nil
		}
		if d, ok := m.x.(*deref); ok {
			return bareVar(d.x), m.f
		}
		x = m.x
	}
}

// isPlain reports whether x does nothing: no call, no assignment.
func isPlain(x expr) bool {
	plain := true
	treeWalk(x, func(n any, in []any) {
		switch n.(type) {
		case *call, *assign, *incDec, *stmtExpr, *builtinCall, *vaOp, *seqExpr, *compoundLit:
			plain = false
		}
	})
	return plain
}

// arenaVars are the variables that are given the first of a list, and the
// lists: one may take from several in turn.
type arenaVars map[*symbol]map[any]bool

func (g arenaVars) add(v *symbol, l any) {
	if g[v] == nil {
		g[v] = map[any]bool{}
	}
	g[v][l] = true
}

// uses looks at what f does with the lists.
func (a *arenas) uses(f *funcDecl) {
	var given arenaVars
	give := func() {
		given = givenIn(f, func(l any) bool { return a.lists[l] != nil })
	}
	treeWalk(f.body, func(n any, in []any) {
		switch n := n.(type) {
		case *deref:
			// list->x, where it is known to have one.
			if l := listOf(n.x); l != nil && a.lists[l] != nil {
				if given == nil {
					give()
				}
				if a.guard(n, in, l, given) < 0 {
					a.lists[l].bad = true
				}
			}
		case *assign:
			l := listOf(n.x)
			s := a.lists[l]
			if l == nil || s == nil || n.op != "=" {
				return
			}
			p, next := arrow(n.y)
			if p == nil || next != s.next {
				return
			}
			// list = p->next
			if given == nil {
				give()
			}
			if v := bareVar(p); listOf(p) != l && (v == nil || !given[v][l]) {
				s.bad = true
				return
			}
			i := a.guard(n, in, l, given)
			if i < 0 || !a.otherwise(f, in[i].(*ifStmt), s) {
				s.bad = true
				return
			}
			s.pops++
		}
	})
}

// guard returns which of in is the if statement that n is run in only if
// the list l is not empty, or -1.
func (a *arenas) guard(n any, in []any, l any, given arenaVars) int {
	for i := len(in) - 1; i >= 0; i-- {
		s, ok := in[i].(*ifStmt)
		if !ok {
			continue
		}
		inner := n
		if i+1 < len(in) {
			inner = in[i+1]
		}
		if inner == any(s.then) && a.some(s.c, l, given) {
			return i
		}
	}
	return -1
}

// some reports whether the condition c says that l is not empty.
func (a *arenas) some(c expr, l any, given arenaVars) bool {
	is := func(x expr) bool {
		if s, ok := bare(x).(*assign); ok && s.op == "=" {
			return listOf(s.y) == l
		}
		v := bareVar(x)
		return listOf(x) == l || v != nil && given[v][l]
	}
	switch e := c.(type) {
	case *cast:
		return a.some(e.x, l, given)
	case *binary:
		switch e.op {
		case "!=":
			return isZero(e.y) && is(e.x) || isZero(e.x) && is(e.y)
		case "&&":
			return a.some(e.x, l, given) || a.some(e.y, l, given)
		case "||":
			return a.some(e.x, l, given) && a.some(e.y, l, given)
		}
		return false
	case *call:
		// A function that fills it, and says whether it has one.
		f := a.fns[callee(e)]
		if f == nil {
			return false
		}
		n, ok := 0, true
		treeWalk(f.body, func(x any, in []any) {
			if r, is := x.(*returnStmt); is {
				n++
				ok = ok && r.x != nil && (isZero(r.x) || a.says(r.x, l))
			}
		})
		return n > 0 && ok
	}
	return is(c)
}

// says reports whether x is list != 0.
func (a *arenas) says(x expr, l any) bool {
	b, ok := bare(x).(*binary)
	return ok && b.op == "!=" && (isZero(b.y) && listOf(b.x) == l || isZero(b.x) && listOf(b.y) == l)
}

// callee is the function that c calls, if c names it.
func callee(c *call) *symbol {
	x := c.fn
	for {
		switch e := x.(type) {
		case *decay:
			x = e.x
			continue
		case *addrOf:
			x = e.x
			continue
		case *deref:
			x = e.x
			continue
		case *cast:
			x = e.x
			continue
		case *varRef:
			if e.sym.kind != symVar {
				return e.sym
			}
		}
		return nil
	}
}

// otherwise reports whether f, which takes from the list s in the then of
// c, calls something that allocates outside of it, which does not fill the
// list.
func (a *arenas) otherwise(f *funcDecl, c *ifStmt, s *arenaList) bool {
	for _, l := range s.fills {
		if l.f == f {
			return false
		}
	}
	found := false
	treeWalk(f.body, func(n any, in []any) {
		e, ok := n.(*call)
		if !ok || found || !e.t.isPtr() {
			return
		}
		for i, x := range in {
			if x == any(c) && (i+1 == len(in) || in[i+1] == any(c.then)) {
				return
			}
		}
		seen := map[*symbol]bool{}
		if !a.allocates(e, seen) {
			return
		}
		for _, l := range s.fills {
			if seen[l.f.sym] {
				return
			}
		}
		found = true
	})
	return found
}

// allocates reports whether the call e, of a function that returns a
// pointer, comes to one of malloc's functions: by name, or by what a
// function that is not here, or is called through a pointer, takes and
// returns. seen gets the functions that were looked at.
func (a *arenas) allocates(e *call, seen map[*symbol]bool) bool {
	s := callee(e)
	if s != nil {
		switch s.name {
		case "malloc", "calloc", "realloc", "aligned_alloc":
			return true
		}
	}
	f := a.fns[s]
	if s == nil || f == nil {
		if !e.t.isPtr() || e.t.elem.kind != kVoid {
			return false
		}
		for _, x := range e.args {
			if x.ty().isInteger() {
				return true
			}
		}
		return false
	}
	if seen[s] {
		return false
	}
	seen[s] = true
	found := false
	treeWalk(f.body, func(n any, in []any) {
		// (All of them, for seen.)
		if c, ok := n.(*call); ok && a.allocates(c, seen) {
			found = true
		}
	})
	return found
}

// givenIn returns the variables of f that are given one of the lists that
// is says.
func givenIn(f *funcDecl, is func(l any) bool) arenaVars {
	given := arenaVars{}
	treeWalk(f.body, func(n any, in []any) {
		switch n := n.(type) {
		case *assign:
			if n.op != "=" {
				return
			}
			if l := listOf(n.y); l != nil && is(l) {
				if v := bareVar(n.x); v != nil && !v.global {
					given.add(v, l)
				}
			}
		case *declStmt:
			for _, v := range n.syms {
				if v.init != nil && v.init.scalar != nil {
					if l := listOf(v.init.scalar); l != nil && is(l) {
						given.add(v, l)
					}
				}
			}
		}
	})
	return given
}

// An arenaBump is a block that objects are put in one after another.
type arenaBump struct {
	bad  bool
	made []arenaMade
}

// arenaMade is where the block is allocated: a statement of in, and whether
// the next one is what the program does if there is no memory.
type arenaMade struct {
	in   []stmt
	at   int
	fail bool
}

// dropBumps takes the blocks away that objects are put in one after another,
// where the program does without one.
func (a *arenas) dropBumps(u *unit) {
	bumps := map[any]*arenaBump{}
	for _, f := range u.funcs {
		treeWalk(f.body, func(n any, in []any) {
			if s, ok := n.(*ifStmt); ok && s.els != nil {
				if l := a.bump(s); l != nil {
					bumps[l] = &arenaBump{}
				}
			}
		})
	}
	if len(bumps) == 0 {
		return
	}
	for _, f := range u.funcs {
		a.bumpUses(f, bumps)
	}
	for _, b := range bumps {
		if b.bad {
			continue
		}
		for _, m := range b.made {
			e := m.in[m.at].(*exprStmt).x.(*assign)
			m.in[m.at] = &exprStmt{&assign{node{e.t, e.p}, "=", e.x, &cast{node{e.x.ty(), e.p}, &intConst{node{tInt, e.p}, 0}}, e.ct}}
			if m.fail {
				m.in[m.at+1] = &emptyStmt{}
			}
		}
	}
}

// bump returns the block that s puts an object in, if it has one, with
// something that allocates in its else:
//
//	if (mem) { p = (T *)&mem[used]; used += n; } else p = malloc(n);
func (a *arenas) bump(s *ifStmt) any {
	then, ok := s.then.(*block)
	if !ok {
		return nil
	}
	var mem, used any
	stepped := false
	for _, x := range then.list {
		e, ok := x.(*exprStmt)
		if !ok {
			continue
		}
		n, ok := e.x.(*assign)
		if !ok {
			continue
		}
		if n.op == "+=" && used != nil && placeOf(n.x) == used {
			stepped = true
		}
		if n.op != "=" || !n.x.ty().isPtr() || n.x.ty().elem.kind != kStruct {
			continue
		}
		b, ok := bare(n.y).(*binary)
		if !ok || b.op != "+" || !b.x.ty().isPtr() || !byteElem(b.x.ty().elem) {
			continue
		}
		if l, o := listOf(b.x), placeOf(b.y); l != nil && o != nil {
			mem, used = l, o
		}
	}
	if !stepped || !a.some(s.c, mem, nil) {
		return nil
	}
	found := false
	treeWalk(s.els, func(n any, in []any) {
		if c, ok := n.(*call); ok && !found && c.t.isPtr() && a.allocates(c, map[*symbol]bool{}) {
			found = true
		}
	})
	if !found {
		return nil
	}
	return mem
}

// placeOf is the member or the static variable that the integer x is.
func placeOf(x expr) any {
	switch e := bare(x).(type) {
	case *member:
		if e.f.bits < 0 && e.t.isInteger() {
			return e.f
		}
	case *varRef:
		if e.sym.kind == symVar && e.sym.global && e.t.isInteger() {
			return e.sym
		}
	}
	return nil
}

// bumpUses looks at what f does with the blocks: where it uses one it has
// to have looked whether there is one, and where it gives one, but for one
// that it has, it has to be one that it allocates.
func (a *arenas) bumpUses(f *funcDecl, bumps map[any]*arenaBump) {
	var given arenaVars
	guarded := func(n any, in []any, l any) bool {
		if given == nil {
			given = givenIn(f, func(l any) bool { return bumps[l] != nil })
		}
		return a.guard(n, in, l, given) >= 0
	}
	treeWalk(f.body, func(n any, in []any) {
		switch n := n.(type) {
		case *deref:
			if l := listOf(n.x); l != nil && bumps[l] != nil && !guarded(n, in, l) {
				bumps[l].bad = true
			}
		case *binary:
			if n.op != "+" && n.op != "-" || !n.t.isPtr() {
				return
			}
			if l := listOf(n.x); l != nil && bumps[l] != nil && !guarded(n, in, l) {
				bumps[l].bad = true
			}
		case *addrOf:
			// (Its own address, not that of what it points to.)
			if _, ok := n.x.(*deref); ok {
				return
			}
			if l := listOf(n.x); l != nil && bumps[l] != nil {
				bumps[l].bad = true
			}
		case *incDec:
			if l := listOf(n.x); l != nil && bumps[l] != nil {
				bumps[l].bad = true
			}
		case *assign:
			l := listOf(n.x)
			b := bumps[l]
			if l == nil || b == nil {
				return
			}
			if n.op != "=" {
				b.bad = true
				return
			}
			if isZero(n.y) || listOf(n.y) == l || guarded(n, in, l) {
				return
			}
			if v := bareVar(n.y); v != nil && given[v][l] {
				return
			}
			c, ok := bare(n.y).(*call)
			if !ok || !a.allocates(c, map[*symbol]bool{}) || len(in) < 2 {
				b.bad = true
				return
			}
			s, ok := in[len(in)-1].(*exprStmt)
			k, ok2 := in[len(in)-2].(*block)
			if !ok || !ok2 {
				b.bad = true
				return
			}
			for i, x := range k.list {
				if x != stmt(s) {
					continue
				}
				m := arenaMade{in: k.list, at: i}
				if i+1 < len(k.list) {
					if t, ok := k.list[i+1].(*ifStmt); ok && t.els == nil {
						m.fail = isNone(t.c, l)
					}
				}
				b.made = append(b.made, m)
				return
			}
			b.bad = true
		}
	})
}

// isNone reports whether x is !l, or l == 0.
func isNone(x expr, l any) bool {
	switch e := x.(type) {
	case *unary:
		return e.op == "!" && listOf(e.x) == l
	case *binary:
		return e.op == "==" && (isZero(e.y) && listOf(e.x) == l || isZero(e.x) && listOf(e.y) == l)
	}
	return false
}
