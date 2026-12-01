// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssagen

import (
	"cmd/compile/internal/ssa"
	"cmd/compile/internal/types"
	"cmd/internal/sys"
)

// ccAMD64Intrinsics are the operations of simd/archsimd that C's
// intrinsics need (simd/archsimd/cc_amd64.go): each is the instruction,
// with no generic operation between.
func ccAMD64Intrinsics(addF func(pkg, fn string, b intrinsicBuilder, archFamilies ...sys.ArchFamily)) {
	addF(simdPackage, "Int16x8.SaturateToInt8Concat", opLen2(ssa.OpAMD64VPACKSSWB128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Int16x8.SaturateToUint8Concat", opLen2(ssa.OpAMD64VPACKUSWB128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Int8x16.InterleaveLo", opLen2(ssa.OpAMD64VPUNPCKLBW128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Int8x16.InterleaveHi", opLen2(ssa.OpAMD64VPUNPCKHBW128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Int16x8.MulHighRounded", opLen2(ssa.OpAMD64VPMULHRSW128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Uint16x8.MinPos", opLen1(ssa.OpAMD64VPHMINPOSUW128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Float32x4.RoundToInt32", opLen1(ssa.OpAMD64VCVTPS2DQ128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Float64x2.RoundToInt32", opLen1(ssa.OpAMD64VCVTPD2DQ128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Float32x4.ConvertLo2ToFloat64", opLen1(ssa.OpAMD64VCVTPS2PD128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Int32x4.ConvertLo2ToFloat64", opLen1(ssa.OpAMD64VCVTDQ2PD128, types.TypeVec128), sys.AMD64)
	addF(simdPackage, "Float32x4.BlendConstant", opLen2Imm8(ssa.OpAMD64VBLENDPS128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Float64x2.BlendConstant", opLen2Imm8(ssa.OpAMD64VBLENDPD128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Int16x8.BlendConstant", opLen2Imm8(ssa.OpAMD64VPBLENDW128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Float32x4.InsertConstant", opLen2Imm8(ssa.OpAMD64VINSERTPS128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Float32x4.DotProductConstant", opLen2Imm8(ssa.OpAMD64VDPPS128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Float64x2.DotProductConstant", opLen2Imm8(ssa.OpAMD64VDPPD128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Uint8x16.SumAbsDiffsConstant", opLen2Imm8(ssa.OpAMD64VMPSADBW128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Float32x4.ShuffleConstant", opLen2Imm8(ssa.OpAMD64VSHUFPS128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Float64x2.ShuffleConstant", opLen2Imm8(ssa.OpAMD64VSHUFPD128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Int32x4.PermuteConstant", opLen1Imm8(ssa.OpAMD64VPSHUFD128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Int16x8.PermuteLoConstant", opLen1Imm8(ssa.OpAMD64VPSHUFLW128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Int16x8.PermuteHiConstant", opLen1Imm8(ssa.OpAMD64VPSHUFHW128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Float32x4.RoundConstant", opLen1Imm8(ssa.OpAMD64VROUNDPS128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Float64x2.RoundConstant", opLen1Imm8(ssa.OpAMD64VROUNDPD128, types.TypeVec128, 0), sys.AMD64)
	addF(simdPackage, "Int8x16.SignBits", opLen1(ssa.OpAMD64VPMOVMSKB128, types.Types[types.TUINT16]), sys.AMD64)
	addF(simdPackage, "Float32x4.SignBits", opLen1(ssa.OpAMD64VMOVMSKPS128, types.Types[types.TUINT8]), sys.AMD64)
	addF(simdPackage, "Float64x2.SignBits", opLen1(ssa.OpAMD64VMOVMSKPD128, types.Types[types.TUINT8]), sys.AMD64)
}
