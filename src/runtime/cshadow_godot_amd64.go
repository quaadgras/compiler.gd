// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package runtime

import "internal/abi"

const cShadowOn = true

// cShadowInit has the engine keep the shadow's addresses for the program:
// nothing of it is memory until it is written (gohost_reserve).
func cShadowInit() {
	if hostcall(abi.FuncPCABI0(gohost_reserve_addr), cShadowBase, cShadowBytes, 0, 0, 0, 0) != 0 {
		throw("runtime: the engine cannot keep the shadow of C's memory")
	}
}
