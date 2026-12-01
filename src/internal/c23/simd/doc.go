// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package simd is C's vectors: the types and the operators of GCC's
// vector extensions (vector_size), and x86's intrinsics, in the Go that
// cmd/cc generates (doc/gd/cc.md, "SIMD"). The vectors are simd/archsimd's
// and so are there with GOEXPERIMENT=simd; a program that has them needs
// AVX, as archsimd's instructions are AVX's.
//
// A vector operator is a function named for the type and the operator:
// Int32x4Add (vec.go). An intrinsic's
// function is named as the intrinsic, with an M for its first letter:
// _mm_add_epi32 is Mm_add_epi32 (x86.go, for the prototypes of cmd/cc's
// headers_simd.go).
package simd
