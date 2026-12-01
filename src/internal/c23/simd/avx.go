// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.simd && amd64

package simd

import "internal/cpu"

func init() {
	if !cpu.X86.HasAVX {
		// Before anything of C's runs: an instruction that is not
		// there would say nothing of why.
		panic("cc: this program was built with GOEXPERIMENT=simd and needs a processor with AVX")
	}
}
