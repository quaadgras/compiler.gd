// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !godot || !thasm

package runtime

func godotTraces(on bool) {}

// godotClaims is for GOOS=godot GOARCH=thasm (os_godot.go).
const godotClaims = false

// sigpanicIsCalled is that sigpanic is called by the code where a pointer
// is nil (GOOS=godot without GOARCH=thasm, where there are no signals:
// the compiler's ssa.ExplicitNilChecks): its caller's frame is as a call
// leaves it, where a signal's handler has it otherwise.
const sigpanicIsCalled = GOOS == "godot"
