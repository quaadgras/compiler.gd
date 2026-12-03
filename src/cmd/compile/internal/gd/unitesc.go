// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gd

import (
	"bufio"
	"os"
	"strings"

	"cmd/compile/internal/base"
	"cmd/compile/internal/ir"
	"cmd/compile/internal/noder"
	"cmd/compile/internal/typecheck"
)

// Escape analysis across units (doc/gd/units.md).
//
// A unit declares the functions of other units that it calls, without
// their bodies, and escape analysis takes what is passed to a function
// without a body to escape. So before the units are compiled, each is
// analysed by itself (-unitsum): what escape analysis finds of the
// parameters of the functions that it defines, with every call to
// another unit's function taken to keep what it is passed, is written
// down; and each unit is then compiled with what was found of those that
// it declares (-unitesc), as though they were imported.
//
// What was found of a function is true of it as it is compiled: its own
// compilation knows more of the functions that it calls, and a function
// that knows more keeps no more of what it is passed.

// unitSumDefined and unitSumDeclared start the lines of a summary file:
// "D name sig text" for a function the unit defines, "U name" for one
// it declares.
const (
	unitSumDefined  = "D"
	unitSumDeclared = "U"
)

// unitFuncSig is what the parameters of a function the unit defines or
// declares have to be for its notes to be those of the other's.
func unitFuncSig(fn *ir.Func) string {
	return fn.Type().LinkString()
}

// unitFunc reports whether fn is a function of the package's that
// other units may define or declare.
func unitFunc(fn *ir.Func) bool {
	return fn.OClosure == nil && !fn.Wrapper() && fn.Nname != nil && !ir.IsBlank(fn.Nname)
}

// writeUnitSum writes the summary of the unit's functions, after escape
// analysis, to the file of -unitsum.
func writeUnitSum(gd *base.Invocation) {
	var b strings.Builder
	for _, fn := range typecheck.Target(gd).Funcs {
		if !unitFunc(fn) {
			continue
		}
		name := fn.Linksym().Name
		if len(fn.Body) == 0 {
			b.WriteString(unitSumDeclared + "\t" + name + "\n")
			continue
		}
		b.WriteString(unitSumDefined + "\t" + name + "\t" + noder.FuncSummaryEscape(unitFuncSig(fn)) + "\t" + noder.UnitEscText(fn.Nname) + "\n")
	}
	if err := os.WriteFile(gd.Flag.UnitSum, []byte(b.String()), 0o666); err != nil {
		gd.Fatalf("units: %v", err)
	}
}

// applyUnitEsc gives the functions that the unit declares what the file
// of -unitesc says of them (lines "name sig text"), and returns the
// functions for escape analysis, which does not analyse those that have
// it again (they are tagged).
func applyUnitEsc(gd *base.Invocation, funcs []*ir.Func) []*ir.Func {
	f, err := os.Open(gd.Flag.UnitEsc)
	if err != nil {
		gd.Fatalf("units: %v", err)
	}
	defer f.Close()
	type sum struct{ sig, text string }
	sums := make(map[string]sum)
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), "\t", 3)
		if len(parts) == 3 {
			sums[parts[0]] = sum{parts[1], parts[2]}
		}
	}
	if err := sc.Err(); err != nil {
		gd.Fatalf("units: %s: %v", gd.Flag.UnitEsc, err)
	}
	for _, fn := range funcs {
		if len(fn.Body) == 0 && unitFunc(fn) {
			s, ok := sums[fn.Linksym().Name]
			if ok && s.sig == noder.FuncSummaryEscape(unitFuncSig(fn)) && noder.ReadUnitEscText(fn.Nname, s.text) {
				// As escape analysis tags a function without a body.
				fn.Pragma |= ir.UintptrKeepAlive
				fn.SetEsc(ir.EscFuncTagged)
				fn.EscMask = ir.EscMaskOf(fn.Type().RecvParams())
			}
		}
	}
	return funcs
}
