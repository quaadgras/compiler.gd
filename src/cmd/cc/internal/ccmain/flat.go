// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"fmt"
	"regexp"
	"strings"
)

// Flat functions. Go's goto may not jump into a block, but C's may (into
// a loop, to a case label inside a statement of its switch, back to a
// setjmp). Such a function's control flow is lowered to labels and gotos
// at the top level of its body; its locals are all declared at the top
// already, so a goto jumps over no declaration.

// needsFlat reports whether f must be lowered.
func needsFlat(f *funcDecl) bool {
	if f.hasGoto || f.setjmps > 0 {
		return true
	}
	nested := false
	var walk func(s stmt, sw *switchStmt, top bool)
	walk = func(s stmt, sw *switchStmt, top bool) {
		switch s := s.(type) {
		case *caseStmt:
			if s.sw != sw || !top {
				nested = true
			}
			walk(s.body, sw, top)
		case *block:
			for _, x := range s.list {
				walk(x, sw, top)
			}
		case *ifStmt:
			walk(s.then, sw, false)
			walk(s.els, sw, false)
		case *whileStmt:
			walk(s.body, sw, false)
		case *doStmt:
			walk(s.body, sw, false)
		case *forStmt:
			walk(s.body, sw, false)
		case *labelStmt:
			walk(s.body, sw, top)
		case *switchStmt:
			if b, ok := s.body.(*block); ok {
				for _, x := range b.list {
					walk(x, s, true)
				}
			} else {
				walk(s.body, s, true)
			}
		}
	}
	walk(f.body, nil, false)
	return nested
}

type flatState struct {
	brk, cont []string
	cases     map[*caseStmt]string
	named     map[string][2]string // a labeled loop's or switch's break and continue
	pending   []string             // the labels of the statement next

	// A statement that no jump enters is generated as any other
	// function's (island): the number of the one that is, the frames
	// around it, and the locals that C declares in each.
	none     bool // there are none: in a closure
	in       int
	islands  int
	frames   int
	declared map[string]int
}

// enteredOnlyAtTop reports whether nothing jumps into the statement s: it
// has no label, and its cases are those of its own switches, where Go
// has them.
func enteredOnlyAtTop(s stmt) bool {
	ok := true
	var walk func(s stmt, sw *switchStmt, top bool)
	walk = func(s stmt, sw *switchStmt, top bool) {
		if !ok {
			return
		}
		switch s := s.(type) {
		case *labelStmt:
			ok = false
		case *caseStmt:
			if s.sw != sw || !top {
				ok = false
				return
			}
			walk(s.body, sw, top)
		case *block:
			for _, x := range s.list {
				walk(x, sw, false)
			}
		case *ifStmt:
			walk(s.then, sw, false)
			walk(s.els, sw, false)
		case *whileStmt:
			walk(s.body, sw, false)
		case *doStmt:
			walk(s.body, sw, false)
		case *forStmt:
			walk(s.init, sw, false)
			walk(s.body, sw, false)
		case *deferStmt:
			ok = false
		case *nestedFuncStmt:
			ok = false
		case *switchStmt:
			if b, isBlock := s.body.(*block); isBlock {
				for _, x := range b.list {
					walk(x, s, true)
				}
			} else {
				walk(s.body, s, true)
			}
		}
	}
	walk(s, nil, false)
	return ok
}

// island generates s, which nothing jumps into, as a Go block, with the
// marks by which islandLocals finds it, if it is of a kind that is worth
// one.
func (g *gen) island(s stmt) bool {
	fs := g.flatSt
	if fs.in != 0 || g.jmp || fs.none || g.fn.exprLabels {
		return false
	}
	switch s := s.(type) {
	case *block:
		if len(s.list) == 0 || !s.scope {
			return false // (a declaration with what it needs first, say, whose names are of the block around it)
		}
	case *ifStmt, *whileStmt, *doStmt, *forStmt, *switchStmt:
	default:
		return false
	}
	if !enteredOnlyAtTop(s) {
		return false
	}
	fs.islands++
	fs.in, fs.frames = fs.islands, len(g.frames)
	save := g.inPlace
	g.inPlace = true
	g.p("{ // island %d", fs.in)
	g.stmt(s)
	g.p("} // island end")
	g.inPlace = save
	fs.in = 0
	return true
}

// leaves returns the label that a break, or a continue, of an island goes
// to: "" if it is of a loop or a switch in the island, which is Go's.
func (g *gen) leaves(label string, cont bool) string {
	fs := g.flatSt
	if fs == nil || fs.in == 0 {
		return ""
	}
	if label != "" {
		if cont {
			return fs.named[label][1]
		}
		return fs.named[label][0]
	}
	for _, f := range g.frames[fs.frames:] {
		if f.kind == frLoop || f.kind == frSwitch && !cont {
			return ""
		}
	}
	if cont {
		return fs.cont[len(fs.cont)-1]
	}
	return fs.brk[len(fs.brk)-1]
}

// ownTemp matches the variables that the translation makes for one
// expression: their values are not kept from one pass of a statement to
// the next.
var ownTemp = regexp.MustCompile(`^__(tmp|complit|new|ptr)?[0-9]+$`)

var anyIdent = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// islandLocals moves the declarations of a flat function's locals, each
// "var x T" and perhaps "_ = x", to the island that has all that names
// the variable, if C declares it there, or it is a temporary. A variable
// that Go moves to the heap is then allocated only where it is used.
func (fs *flatState) islandLocals(locals, cells, text string) (string, string) {
	if fs.islands == 0 {
		return locals, text
	}
	type seg struct {
		island bool
		text   strings.Builder
		decls  strings.Builder
	}
	segs := []*seg{{}}
	where := map[string]int{} // a name's segment; -1 if it is in more than one
	for _, l := range strings.SplitAfter(text, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "{ // island ") {
			segs = append(segs, &seg{island: true})
			continue
		}
		if t == "} // island end" {
			segs = append(segs, &seg{})
			continue
		}
		k := len(segs) - 1
		segs[k].text.WriteString(l)
		for _, n := range anyIdent.FindAllString(l, -1) {
			if w, ok := where[n]; !ok {
				where[n] = k
			} else if w != k {
				where[n] = -1
			}
		}
	}
	for _, n := range anyIdent.FindAllString(cells, -1) {
		where[n] = -1
	}
	var rest strings.Builder
	lines := strings.SplitAfter(locals, "\n")
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if f := strings.Fields(l); len(f) >= 3 && f[0] == "var" && (ownTemp.MatchString(f[1]) || fs.declared[f[1]] != 0) {
			if i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "_ = "+f[1] {
				i++
				l += lines[i]
			}
			if k, ok := where[f[1]]; ok && k > 0 && segs[k].island {
				segs[k].decls.WriteString(l)
				continue
			}
		}
		rest.WriteString(l)
	}
	var b strings.Builder
	for _, s := range segs {
		if !s.island {
			b.WriteString(s.text.String())
			continue
		}
		decls, body := sinkLocals(s.decls.String(), s.text.String(), false)
		b.WriteString("{\n" + decls + body + "}\n")
	}
	return rest.String(), b.String()
}

func (g *gen) label() string {
	g.tmpN++
	return fmt.Sprintf("F%d", g.tmpN)
}

func (g *gen) placeLabel(l string) {
	g.p("%s:", l)
	g.p(";")
}

// flatStmt generates s lowered.
func (g *gen) flatStmt(s stmt) {
	fs := g.flatSt
	switch s.(type) {
	case *labelStmt, *caseStmt:
	default:
		defer func() { fs.pending = nil }()
	}
	switch s.(type) {
	case *block, *ifStmt:
		if g.island(s) {
			return
		}
	default:
		// (A labeled loop's label may be a break's.)
		if len(fs.pending) == 0 && g.island(s) {
			return
		}
	}
	switch s := s.(type) {
	case nil, *emptyStmt:
	case *block:
		g.blockStmts(s, g.flatStmt)
	case *deferStmt:
		g.flatStmt(s.body)
	case *ifStmt:
		if eff, v, ok := constCond(s.c); ok && !hasTarget(s) {
			if eff != nil {
				g.effect(eff)
			}
			if v {
				g.flatStmt(s.then)
			} else {
				g.flatStmt(s.els)
			}
			return
		}
		if eff, v, ok := constCond(s.c); ok && !v {
			// if (0) { ... case 2: ... }: the start is dead.
			if eff != nil {
				g.effect(eff)
			}
			els, end := g.label(), g.label()
			g.p("goto %s", els)
			g.deadStmt(s.then)
			g.p("goto %s", end)
			g.placeLabel(els)
			g.flatStmt(s.els)
			g.placeLabel(end)
			return
		}
		els, end := g.label(), g.label()
		g.p("if !(%s) { goto %s }", g.cond(s.c), els)
		g.flatStmt(s.then)
		g.p("goto %s", end)
		g.placeLabel(els)
		g.flatStmt(s.els)
		g.placeLabel(end)
	case *whileStmt:
		top, brk := g.label(), g.label()
		g.placeLabel(top)
		g.p("if !(%s) { goto %s }", g.cond(s.c), brk)
		fs.brk, fs.cont = append(fs.brk, brk), append(fs.cont, top)
		g.named(brk, top)
		g.inFrame(frLoop, s.body, g.flatStmt)
		fs.brk, fs.cont = fs.brk[:len(fs.brk)-1], fs.cont[:len(fs.cont)-1]
		g.p("goto %s", top)
		g.placeLabel(brk)
	case *doStmt:
		top, cont, brk := g.label(), g.label(), g.label()
		g.placeLabel(top)
		fs.brk, fs.cont = append(fs.brk, brk), append(fs.cont, cont)
		g.named(brk, cont)
		g.inFrame(frLoop, s.body, g.flatStmt)
		fs.brk, fs.cont = fs.brk[:len(fs.brk)-1], fs.cont[:len(fs.cont)-1]
		g.placeLabel(cont)
		g.p("if %s { goto %s }", g.cond(s.c), top)
		g.placeLabel(brk)
	case *forStmt:
		names := fs.pending
		fs.pending = nil
		g.flatStmt(s.init)
		fs.pending = names
		top, cont, brk := g.label(), g.label(), g.label()
		g.placeLabel(top)
		if s.c != nil {
			g.p("if !(%s) { goto %s }", g.cond(s.c), brk)
		}
		fs.brk, fs.cont = append(fs.brk, brk), append(fs.cont, cont)
		g.named(brk, cont)
		g.inFrame(frLoop, s.body, g.flatStmt)
		fs.brk, fs.cont = fs.brk[:len(fs.brk)-1], fs.cont[:len(fs.cont)-1]
		g.placeLabel(cont)
		if s.post != nil {
			g.effect(s.post)
		}
		g.p("goto %s", top)
		g.placeLabel(brk)
	case *switchStmt:
		x := g.rv(s.x)
		t := g.tmp(g.gt(s.x.ty()))
		g.p("%s = %s", t, x)
		brk := g.label()
		// A Go switch of gotos, which Go makes a jump table (an
		// interpreter's loop is such a switch); GNU's case ranges are
		// tested first.
		dflt := brk
		var single []*caseStmt
		for _, c := range s.cases {
			l := g.label()
			fs.cases[c] = l
			switch {
			case c.dflt:
				dflt = l
			case c.lo == c.hi:
				single = append(single, c)
			default:
				g.p("if %s >= %s && %s <= %s { goto %s }", t, constLit(s.x.ty(), c.lo), t, constLit(s.x.ty(), c.hi), l)
			}
		}
		g.p("switch %s {", t)
		for _, c := range single {
			g.p("case %s:", constLit(s.x.ty(), c.lo))
			g.p("goto %s", fs.cases[c])
		}
		g.p("}")
		g.p("goto %s", dflt)
		fs.brk = append(fs.brk, brk)
		g.named(brk, "")
		g.inFrame(frSwitch, s.body, g.deadStmt)
		fs.brk = fs.brk[:len(fs.brk)-1]
		g.placeLabel(brk)
	case *caseStmt:
		g.placeLabel(fs.cases[s])
		g.flatStmt(s.body)
	case *breakStmt:
		g.exitsForBreak(false)
		if s.label != "" {
			g.p("goto %s", fs.named[s.label][0])
			return
		}
		g.p("goto %s", fs.brk[len(fs.brk)-1])
	case *continueStmt:
		g.exitsForBreak(true)
		if s.label != "" {
			g.p("goto %s", fs.named[s.label][1])
			return
		}
		g.p("goto %s", fs.cont[len(fs.cont)-1])
	case *labelStmt:
		g.placeLabel("L_" + s.l.goName())
		fs.pending = append(fs.pending, s.l.name)
		g.flatStmt(s.body)
	default:
		g.stmt(s)
	}
}

// deadStmt generates s, which cannot be reached at its start.
func (g *gen) deadStmt(s stmt) {
	if b, ok := s.(*block); ok {
		for _, x := range liveFrom(b.list, true) {
			g.flatStmt(x)
		}
		return
	}
	if hasTarget(s) {
		g.flatStmt(s)
	}
}

// named records a loop or switch's labels for break and continue with
// its label's name.
func (g *gen) named(brk, cont string) {
	fs := g.flatSt
	if fs.named == nil {
		fs.named = map[string][2]string{}
	}
	for _, l := range fs.pending {
		fs.named[l] = [2]string{brk, cont}
	}
	fs.pending = nil
}

var labelDef = regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*):\n\s*;\n`)
var labelUse = regexp.MustCompile(`goto ([A-Za-z_][A-Za-z0-9_]*)`)

// dropUnusedLabels removes the labels no goto names: Go rejects them.
func dropUnusedLabels(body string) string {
	used := map[string]bool{}
	for _, m := range labelUse.FindAllStringSubmatch(body, -1) {
		used[m[1]] = true
	}
	return labelDef.ReplaceAllStringFunc(body, func(s string) string {
		name := strings.TrimSpace(s)
		name = name[:strings.IndexByte(name, ':')]
		if used[name] {
			return s
		}
		return ""
	})
}

// live drops the statements of list that cannot run: after a jump, up to
// one a jump could reach (a label or a case inside it). GCC drops them
// even when not optimizing, and with them their references (to functions
// never defined, say).
func live(list []stmt) []stmt { return liveFrom(list, false) }

// liveFrom is live, for a list that cannot be reached at its start if
// dead.
func liveFrom(list []stmt, dead bool) []stmt {
	var out []stmt
	for _, s := range list {
		if dead && !hasTarget(s) {
			continue
		}
		dead = false
		out = append(out, s)
		if isJump(s) {
			dead = true
		}
	}
	return out
}

func isJump(s stmt) bool {
	switch s := s.(type) {
	case *breakStmt, *continueStmt, *returnStmt, *gotoStmt:
		return true
	case *exprStmt:
		if c, ok := s.x.(*call); ok && c.ft.noreturn {
			return true
		}
	case *block:
		l := live(s.list)
		return len(l) > 0 && isJump(l[len(l)-1]) && !hasTarget(s)
	case *caseStmt:
		return isJump(s.body)
	case *labelStmt:
		return isJump(s.body)
	case *ifStmt:
		if _, v, ok := constCond(s.c); ok && !hasTarget(s) {
			if v {
				return isJump(s.then)
			}
			return s.els != nil && isJump(s.els)
		}
		return s.els != nil && isJump(s.then) && isJump(s.els)
	}
	return false
}

// hasTarget reports whether s has a label or case a jump may reach.
func hasTarget(s stmt) bool {
	found := false
	var walk func(s stmt)
	walk = func(s stmt) {
		if found {
			return
		}
		switch s := s.(type) {
		case *labelStmt, *caseStmt:
			found = true
		case *block:
			for _, x := range s.list {
				walk(x)
			}
		case *ifStmt:
			walk(s.then)
			walk(s.els)
		case *whileStmt:
			walk(s.body)
		case *doStmt:
			walk(s.body)
		case *forStmt:
			walk(s.body)
		case *switchStmt:
			// Its cases are its own; its labels are not.
			walk(s.body)
		}
	}
	walk(s)
	return found
}

// constCond reports the value of a condition that is constant but for
// effects first (x, 0): the effects, and the value.
func constCond(e expr) (expr, bool, bool) {
	switch e := e.(type) {
	case *intConst:
		return nil, e.v != 0, true
	case *binary:
		if e.op == "," {
			if c, ok := e.y.(*intConst); ok {
				return e.x, c.v != 0, true
			}
		}
	}
	return nil, false, false
}

// refer counts a reference to s, an object, that code may be generated of.
func (p *parser) refer(s *symbol) {
	if s.kind == symVar && p.unevaluated == 0 && p.translationTime == 0 {
		s.refs++
	}
}

// labelTable returns the static array t of x, t[i], the operand of a goto
// to a label's address, and i, if t is one of labels' addresses and
// nothing else.
func labelTable(x expr) (*symbol, expr) {
	for {
		c, ok := x.(*cast)
		if !ok || !c.x.ty().isPtr() {
			break
		}
		x = c.x
	}
	d, ok := x.(*deref)
	if !ok {
		return nil, nil
	}
	b, ok := d.x.(*binary)
	if !ok || b.op != "+" || !b.y.ty().isInteger() {
		return nil, nil
	}
	a, ok := b.x.(*decay)
	if !ok {
		return nil, nil
	}
	v, ok := a.x.(*varRef)
	if !ok || v.sym.kind != symVar || !v.sym.global || v.sym.linkage == 'e' || v.sym.tls || v.sym.t.kind != kArray || !v.sym.t.elem.isPtr() || v.sym.t.elem.q&qVolatile != 0 {
		return nil, nil
	}
	return v.sym, b.y
}

// gotoTable generates goto *t[i] as a switch on i, if t is a table of
// labels' addresses that is only gone through (labelTable): nothing
// changes it, and an address need not be made of i and a label of that.
func (g *gen) gotoTable(x expr) bool {
	t, i := labelTable(x)
	if t == nil || t.init == nil || t.refs != t.tableRefs || len(t.init.items) == 0 {
		return false
	}
	labels := make([]*label, t.t.n)
	for _, it := range t.init.items {
		e := it.x
		for {
			c, ok := e.(*cast)
			if !ok {
				break
			}
			e = c.x
		}
		l, ok := e.(*labelAddr)
		if !ok || it.f != nil || it.off%target.ptrSize != 0 || it.off/target.ptrSize >= t.t.n {
			return false
		}
		labels[it.off/target.ptrSize] = l.l
	}
	mine := map[*label]bool{}
	for _, l := range g.fn.addrLabels {
		mine[l] = true
	}
	for _, l := range labels {
		if l == nil || !mine[l] {
			return false
		}
	}
	g.p("switch %s {", g.rv(i))
	for k, l := range labels {
		g.p("case %d:", k)
		g.p("goto L_%s", l.goName())
	}
	g.p("default:")
	g.p("c23.Trap()")
	g.p("}")
	return true
}
