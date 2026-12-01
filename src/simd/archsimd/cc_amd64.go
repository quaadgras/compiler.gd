// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.simd && amd64

package archsimd

// What C's intrinsics need besides (internal/c23/simd). The parameters c,
// mask and mode are the instructions' immediates: one that is no constant
// is a jump table.

// SaturateToInt8Concat converts the elements of x, then those of y, to 8 bits with saturation.
//
// Asm: VPACKSSWB, CPU Feature: AVX
func (x Int16x8) SaturateToInt8Concat(y Int16x8) Int8x16

// SaturateToUint8Concat converts the elements of x, then those of y, to 8 unsigned bits with saturation.
//
// Asm: VPACKUSWB, CPU Feature: AVX
func (x Int16x8) SaturateToUint8Concat(y Int16x8) Uint8x16

// InterleaveLo interleaves the elements of the low halves of x and y.
//
// Asm: VPUNPCKLBW, CPU Feature: AVX
func (x Int8x16) InterleaveLo(y Int8x16) Int8x16

// InterleaveHi interleaves the elements of the high halves of x and y.
//
// Asm: VPUNPCKHBW, CPU Feature: AVX
func (x Int8x16) InterleaveHi(y Int8x16) Int8x16

// MulHighRounded multiplies the elements and shifts each product right by 15 bits, rounding it.
//
// Asm: VPMULHRSW, CPU Feature: AVX
func (x Int16x8) MulHighRounded(y Int16x8) Int16x8

// MinPos is the least element of x, and as element 1 its index.
//
// Asm: VPHMINPOSUW, CPU Feature: AVX
func (x Uint16x8) MinPos() Uint16x8

// RoundToInt32 converts the elements to integers, rounding them as the current rounding mode says.
//
// Asm: VCVTPS2DQ, CPU Feature: AVX
func (x Float32x4) RoundToInt32() Int32x4

// RoundToInt32 converts the elements to integers, rounding them as the current rounding mode says; elements 2 and 3 are 0.
//
// Asm: VCVTPD2DQX, CPU Feature: AVX
func (x Float64x2) RoundToInt32() Int32x4

// ConvertLo2ToFloat64 converts elements 0 and 1.
//
// Asm: VCVTPS2PD, CPU Feature: AVX
func (x Float32x4) ConvertLo2ToFloat64() Float64x2

// ConvertLo2ToFloat64 converts elements 0 and 1.
//
// Asm: VCVTDQ2PD, CPU Feature: AVX
func (x Int32x4) ConvertLo2ToFloat64() Float64x2

// BlendConstant is the elements of y that mask has a bit for, and of x elsewhere.
//
// Asm: VBLENDPS, CPU Feature: AVX
func (x Float32x4) BlendConstant(mask uint8, y Float32x4) Float32x4

// BlendConstant is the elements of y that mask has a bit for, and of x elsewhere.
//
// Asm: VBLENDPD, CPU Feature: AVX
func (x Float64x2) BlendConstant(mask uint8, y Float64x2) Float64x2

// BlendConstant is the elements of y that mask has a bit for, and of x elsewhere.
//
// Asm: VPBLENDW, CPU Feature: AVX
func (x Int16x8) BlendConstant(mask uint8, y Int16x8) Int16x8

// InsertConstant is x with an element of y: c is the element's index in y (bits 6, 7), in x (4, 5), and the elements made 0 (0 to 3).
//
// Asm: VINSERTPS, CPU Feature: AVX
func (x Float32x4) InsertConstant(c uint8, y Float32x4) Float32x4

// DotProductConstant is the sum of the products of the elements that c's bits 4 to 7 choose, as the elements that bits 0 to 3 choose.
//
// Asm: VDPPS, CPU Feature: AVX
func (x Float32x4) DotProductConstant(c uint8, y Float32x4) Float32x4

// DotProductConstant is the sum of the products of the elements that c's bits 4 and 5 choose, as the elements that bits 0 and 1 choose.
//
// Asm: VDPPD, CPU Feature: AVX
func (x Float64x2) DotProductConstant(c uint8, y Float64x2) Float64x2

// SumAbsDiffsConstant is eight sums of the absolute differences of four bytes of y and four of x at each offset.
//
// Asm: VMPSADBW, CPU Feature: AVX
func (x Uint8x16) SumAbsDiffsConstant(c uint8, y Uint8x16) Uint16x8

// ShuffleConstant is two elements of x and two of y, whose indices are c's.
//
// Asm: VSHUFPS, CPU Feature: AVX
func (x Float32x4) ShuffleConstant(c uint8, y Float32x4) Float32x4

// ShuffleConstant is an element of x and one of y, whose indices are c's.
//
// Asm: VSHUFPD, CPU Feature: AVX
func (x Float64x2) ShuffleConstant(c uint8, y Float64x2) Float64x2

// PermuteConstant is the elements of x whose indices are c's.
//
// Asm: VPSHUFD, CPU Feature: AVX
func (x Int32x4) PermuteConstant(c uint8) Int32x4

// PermuteLoConstant is x with the elements of its low half that c's indices say there.
//
// Asm: VPSHUFLW, CPU Feature: AVX
func (x Int16x8) PermuteLoConstant(c uint8) Int16x8

// PermuteHiConstant is x with the elements of its high half that c's indices say there.
//
// Asm: VPSHUFHW, CPU Feature: AVX
func (x Int16x8) PermuteHiConstant(c uint8) Int16x8

// RoundConstant rounds the elements as mode says.
//
// Asm: VROUNDPS, CPU Feature: AVX
func (x Float32x4) RoundConstant(mode uint8) Float32x4

// RoundConstant rounds the elements as mode says.
//
// Asm: VROUNDPD, CPU Feature: AVX
func (x Float64x2) RoundConstant(mode uint8) Float64x2

// SignBits is the sign bits of the elements.
//
// Asm: VPMOVMSKB, CPU Feature: AVX
func (x Int8x16) SignBits() uint16

// SignBits is the sign bits of the elements.
//
// Asm: VMOVMSKPS, CPU Feature: AVX
func (x Float32x4) SignBits() uint8

// SignBits is the sign bits of the elements.
//
// Asm: VMOVMSKPD, CPU Feature: AVX
func (x Float64x2) SignBits() uint8
