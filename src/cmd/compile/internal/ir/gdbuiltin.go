// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ir

import (
	"internal/buildcfg"
)

// GDBuiltin returns the name of the Godot engine's function that is called
// in place of fn's body, or "" (GOOS=godot GOARCH=thasm, where the engine's
// code is the machine's and the program's is not). fn has the name in a
// //gd: comment, as graphics.gd's functions that are the engine's own do
// (which of them are short enough to stay the program's own code is the
// caller's to say: see ssagen.CreateGDUnsafe).
// receiver is one) are floating-point numbers, which the engine has as
// float64s, as it has a result that is one; a result that is a struct of
// floating-point numbers is returned as it is. (A function of type
// parameters has the dictionary as well, which the engine's function
// does not read.)
func GDBuiltin(fn *Func) string {
	if fn.GDTag == "" || !buildcfg.Thasm || buildcfg.GOOS != "godot" {
		return ""
	}
	sig := fn.Type()
	if sig == nil {
		return ""
	}
	floats := 0
	for _, p := range sig.RecvParams() {
		switch {
		case p.Type.IsFloat():
			floats++
		case p.Sym != nil && p.Sym.Name == typecheckDictName:
		default:
			return ""
		}
	}
	if floats == 0 || floats > 8 || sig.NumResults() != 1 {
		return ""
	}
	result := sig.Result(0).Type
	if result.IsFloat() {
		return fn.GDTag
	}
	if !result.IsStruct() || result.NumFields() > 4 {
		return ""
	}
	for _, f := range result.Fields() {
		if !f.Type.IsFloat() || f.Type.Kind() != result.Field(0).Type.Kind() {
			return ""
		}
	}
	return fn.GDTag
}

// (typecheck.LocalDictName, which this package cannot import.)
const typecheckDictName = ".dict"
