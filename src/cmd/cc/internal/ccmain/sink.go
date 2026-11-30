// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"go/ast"
	goparser "go/parser"
	gotoken "go/token"
	"sort"
	"strings"
)

// sinkLocals moves declarations at the top of a function to where they
// are used. The objects that the translation makes itself (the temporary
// objects of C++'s expressions, above all) are declared at the top,
// where every use of them is in their scope. But Go clears a variable
// where it is declared, and allocates it there if it is moved to the
// heap: the string that an error's message is made in would be, in each
// call of the function, whether there is an error or not.
//
// locals are the declarations, each "var x T", followed by "_ = x" if
// that has to be, and text is the body. A variable is declared before
// the first statement that names it in the innermost block that all its
// uses are in, except that it is not moved into a loop, or a function
// literal, where it would be another variable each time around: so it
// is cleared no more often than it was. A block that always returns, and
// is not left in another way, is entered once at most: into that one,
// any variable is moved.
//
// If the function has labels, a goto may come back to a block, or may
// not jump over a declaration: then only such a block is moved into, to
// its beginning.
func sinkLocals(locals, text string, labels bool) (string, string) {
	type local struct{ name, decl string }
	var vars []local
	index := map[string]int{}
	var rest strings.Builder
	lines := strings.SplitAfter(locals, "\n")
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		f := strings.Fields(l)
		if len(f) < 3 || f[0] != "var" || !objectType(f[2]) && !strings.Contains(text, "&"+f[1]) {
			rest.WriteString(l)
			continue
		}
		if i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "_ = "+f[1] {
			i++
			l += lines[i]
		}
		index[f[1]] = len(vars)
		vars = append(vars, local{f[1], l})
	}
	if len(vars) == 0 {
		return locals, text
	}
	const prefix = "package p\nfunc _() {\n"
	fset := gotoken.NewFileSet()
	file, err := goparser.ParseFile(fset, "", prefix+text+"\n}\n", goparser.SkipObjectResolution)
	if err != nil {
		return locals, text // not whole without what is around it
	}
	offset := func(p gotoken.Pos) int { return fset.Position(p).Offset - len(prefix) }

	// Where each variable is used: in which lists of statements, from
	// the outermost, and by which statement of each.
	type step struct {
		list []ast.Stmt
		i    int
	}
	type use []step
	type blockInfo struct {
		once    bool // it is entered once at most: it always returns
		barrier bool // it is a loop's body, or a function literal's
	}
	info := map[*ast.Stmt]blockInfo{} // by a list's first statement
	common := make([]use, len(vars))
	first := make([]map[*ast.Stmt]int, len(vars)) // the first statement of each list that uses it
	var path use
	unknown := false // a statement that the generated code has none of
	note := func(v int) {
		if common[v] == nil {
			common[v] = append(use{}, path...)
			first[v] = map[*ast.Stmt]int{}
		} else {
			n := 0
			for n < len(path) && n < len(common[v]) && &path[n].list[0] == &common[v][n].list[0] {
				n++
			}
			common[v] = common[v][:n]
		}
		for _, s := range path {
			if i, ok := first[v][&s.list[0]]; !ok || s.i < i {
				first[v][&s.list[0]] = s.i
			}
		}
	}
	var visit func(n ast.Node, barrier, lit bool)
	list := func(l []ast.Stmt, barrier, lit bool) {
		if len(l) == 0 {
			return
		}
		info[&l[0]] = blockInfo{!lit && alwaysReturns(l), barrier}
		path = append(path, step{l, 0})
		at := len(path) - 1
		for i, s := range l {
			path[at].i = i
			visit(s, false, lit)
		}
		path = path[:at]
	}
	// barrier is for the block that n is, or that is the next in it.
	visit = func(n ast.Node, barrier, lit bool) {
		ast.Inspect(n, func(m ast.Node) bool {
			switch m := m.(type) {
			case nil:
				return false
			case *ast.BlockStmt:
				list(m.List, barrier, lit)
				return false
			case *ast.SwitchStmt:
				// Its block has only clauses: nothing is declared there.
				if m.Init != nil {
					visit(m.Init, false, lit)
				}
				if m.Tag != nil {
					visit(m.Tag, false, lit)
				}
				for _, c := range m.Body.List {
					visit(c, false, lit)
				}
				return false
			case *ast.TypeSwitchStmt, *ast.SelectStmt:
				unknown = true
			case *ast.CaseClause:
				for _, x := range m.List {
					visit(x, false, lit)
				}
				list(m.Body, false, lit)
				return false
			case *ast.ForStmt:
				for _, s := range []ast.Stmt{m.Init, m.Post} {
					if s != nil {
						visit(s, false, lit)
					}
				}
				if m.Cond != nil {
					visit(m.Cond, false, lit)
				}
				list(m.Body.List, true, lit)
				return false
			case *ast.RangeStmt:
				for _, x := range []ast.Expr{m.Key, m.Value, m.X} {
					if x != nil {
						visit(x, false, lit)
					}
				}
				list(m.Body.List, true, lit)
				return false
			case *ast.FuncLit:
				list(m.Body.List, true, true)
				return false
			case *ast.SelectorExpr:
				visit(m.X, false, lit)
				return false
			case *ast.KeyValueExpr:
				if _, ok := m.Key.(*ast.Ident); !ok {
					visit(m.Key, false, lit)
				}
				visit(m.Value, false, lit)
				return false
			case *ast.Ident:
				if v, ok := index[m.Name]; ok {
					note(v)
				}
			}
			return true
		})
	}
	list(file.Decls[0].(*ast.FuncDecl).Body.List, false, false)

	if unknown {
		return locals, text
	}
	type insertion struct {
		at   int
		decl string
	}
	var ins []insertion
	for v, l := range vars {
		u := common[v]
		if len(u) == 0 {
			rest.WriteString(l.decl)
			continue
		}
		best, barrier := 0, false
		for k := 1; k < len(u); k++ {
			b := info[&u[k].list[0]]
			barrier = barrier || b.barrier || labels
			if b.once {
				barrier = false
			}
			if !barrier {
				best = k
			}
		}
		s := u[best].list
		switch {
		case !labels:
			ins = append(ins, insertion{offset(s[first[v][&s[0]]].Pos()), l.decl})
		case best > 0:
			ins = append(ins, insertion{offset(s[0].Pos()), l.decl})
		default:
			rest.WriteString(l.decl)
		}
	}
	sort.SliceStable(ins, func(i, j int) bool { return ins[i].at < ins[j].at })
	var b strings.Builder
	at := 0
	for _, x := range ins {
		b.WriteString(text[at:x.at])
		b.WriteString(x.decl)
		at = x.at
	}
	b.WriteString(text[at:])
	return rest.String(), b.String()
}

// objectType reports whether a variable of the Go type t, as the
// generated code has it, is more than a word or so to clear.
func objectType(t string) bool {
	return strings.HasPrefix(t, "struct_") || strings.HasPrefix(t, "union_") || strings.HasPrefix(t, "[")
}

// alwaysReturns reports whether the statements l, once begun, end with
// a return of the function: the last is one, and nothing in them goes
// anywhere else (a break, a continue, a goto, a label to come back to).
func alwaysReturns(l []ast.Stmt) bool {
	switch s := l[len(l)-1].(type) {
	case *ast.ReturnStmt:
	case *ast.BlockStmt:
		if len(s.List) == 0 || !alwaysReturns(s.List) {
			return false
		}
	default:
		return false
	}
	ok := true
	for _, s := range l {
		ast.Inspect(s, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.BranchStmt, *ast.LabeledStmt:
				ok = false
			case *ast.FuncLit:
				return false
			}
			return ok
		})
	}
	return ok
}
