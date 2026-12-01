// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.simd && amd64

package simd

import "math/bits"

// The intrinsics, for which cmd/cc's headers have the prototypes
// (headers_simd.go there): _mm_add_epi32 is Mm_add_epi32. The compiler
// inlines them all; an unsigned char is an immediate.

type (
	M128  = Float32x4
	M128d = Float64x2
	M128i = Int64x2
)

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// ss is a with e as element 0, as sd is.
func ss(a M128, e float32) M128 { return a.BlendConstant(1, M128{}.SetElem(0, e)) }

func sd(a M128d, e float64) M128d { return a.BlendConstant(1, M128d{}.SetElem(0, e)) }

func set4(a, b, c, d float32) M128 {
	x := M128{}.SetElem(0, a).InsertConstant(0x10, M128{}.SetElem(0, b))
	return x.InsertConstant(0x20, M128{}.SetElem(0, c)).InsertConstant(0x30, M128{}.SetElem(0, d))
}

func set2(a, b float64) M128d {
	return M128d{}.SetElem(0, a).ShuffleConstant(0, M128d{}.SetElem(0, b))
}

// f64i64 is x truncated, or if that is no int64 what cvttsd2si makes it.
func f64i64(x float64) int64 {
	if x >= -1<<63 && x < 1<<63 {
		return int64(x)
	}
	return -1 << 63
}

// crc8 and crc64 are the CRC-32C of a byte and of n bytes.
func crc8(c uint32, v uint8) uint32 {
	c ^= uint32(v)
	for range 8 {
		c = c>>1 ^ 0x82f63b78&-(c&1)
	}
	return c
}

func crc64(c uint32, v uint64, n int) uint32 {
	for range n {
		c = crc8(c, uint8(v))
		v >>= 8
	}
	return c
}

func Mm_add_ps(a M128, b M128) M128 { return a.Add(b) }

func Mm_sub_ps(a M128, b M128) M128 { return a.Sub(b) }

func Mm_mul_ps(a M128, b M128) M128 { return a.Mul(b) }

func Mm_div_ps(a M128, b M128) M128 { return a.Div(b) }

func Mm_min_ps(a M128, b M128) M128 { return a.Min(b) }

func Mm_max_ps(a M128, b M128) M128 { return a.Max(b) }

func Mm_sqrt_ps(a M128) M128 { return a.Sqrt() }

func Mm_rcp_ps(a M128) M128 { return a.Reciprocal() }

func Mm_rsqrt_ps(a M128) M128 { return a.ReciprocalSqrt() }

func Mm_add_ss(a M128, b M128) M128 { return ss(a, a.GetElem(0)+b.GetElem(0)) }

func Mm_sub_ss(a M128, b M128) M128 { return ss(a, a.GetElem(0)-b.GetElem(0)) }

func Mm_mul_ss(a M128, b M128) M128 { return ss(a, a.GetElem(0)*b.GetElem(0)) }

func Mm_div_ss(a M128, b M128) M128 { return ss(a, a.GetElem(0)/b.GetElem(0)) }

func Mm_min_ss(a M128, b M128) M128 { return a.BlendConstant(1, a.Min(b)) }

func Mm_max_ss(a M128, b M128) M128 { return a.BlendConstant(1, a.Max(b)) }

func Mm_sqrt_ss(a M128) M128 { return a.BlendConstant(1, a.Sqrt()) }

func Mm_rcp_ss(a M128) M128 { return a.BlendConstant(1, a.Reciprocal()) }

func Mm_rsqrt_ss(a M128) M128 { return a.BlendConstant(1, a.ReciprocalSqrt()) }

func Mm_and_ps(a M128, b M128) M128 { return a.AsInt32x4().And(b.AsInt32x4()).AsFloat32x4() }

func Mm_or_ps(a M128, b M128) M128 { return a.AsInt32x4().Or(b.AsInt32x4()).AsFloat32x4() }

func Mm_xor_ps(a M128, b M128) M128 { return a.AsInt32x4().Xor(b.AsInt32x4()).AsFloat32x4() }

func Mm_andnot_ps(a M128, b M128) M128 { return b.AsInt32x4().AndNot(a.AsInt32x4()).AsFloat32x4() }

func Mm_cmpeq_ps(a M128, b M128) M128 { return a.Equal(b).ToInt32x4().AsFloat32x4() }

func Mm_cmplt_ps(a M128, b M128) M128 { return a.Less(b).ToInt32x4().AsFloat32x4() }

func Mm_cmple_ps(a M128, b M128) M128 { return a.LessEqual(b).ToInt32x4().AsFloat32x4() }

func Mm_cmpgt_ps(a M128, b M128) M128 { return b.Less(a).ToInt32x4().AsFloat32x4() }

func Mm_cmpge_ps(a M128, b M128) M128 { return b.LessEqual(a).ToInt32x4().AsFloat32x4() }

func Mm_cmpneq_ps(a M128, b M128) M128 { return a.NotEqual(b).ToInt32x4().AsFloat32x4() }

func Mm_cmpnlt_ps(a M128, b M128) M128 { return Int32x4Not(a.Less(b).ToInt32x4()).AsFloat32x4() }

func Mm_cmpnle_ps(a M128, b M128) M128 { return Int32x4Not(a.LessEqual(b).ToInt32x4()).AsFloat32x4() }

func Mm_cmpngt_ps(a M128, b M128) M128 { return Int32x4Not(b.Less(a).ToInt32x4()).AsFloat32x4() }

func Mm_cmpnge_ps(a M128, b M128) M128 { return Int32x4Not(b.LessEqual(a).ToInt32x4()).AsFloat32x4() }

func Mm_cmpunord_ps(a M128, b M128) M128 { return a.IsNaN().Or(b.IsNaN()).ToInt32x4().AsFloat32x4() }

func Mm_cmpord_ps(a M128, b M128) M128 { return a.Equal(a).And(b.Equal(b)).ToInt32x4().AsFloat32x4() }

func Mm_cmpeq_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpeq_ps(a, b)) }

func Mm_cmplt_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmplt_ps(a, b)) }

func Mm_cmple_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmple_ps(a, b)) }

func Mm_cmpgt_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpgt_ps(a, b)) }

func Mm_cmpge_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpge_ps(a, b)) }

func Mm_cmpneq_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpneq_ps(a, b)) }

func Mm_cmpnlt_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpnlt_ps(a, b)) }

func Mm_cmpnle_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpnle_ps(a, b)) }

func Mm_cmpngt_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpngt_ps(a, b)) }

func Mm_cmpnge_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpnge_ps(a, b)) }

func Mm_cmpunord_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpunord_ps(a, b)) }

func Mm_cmpord_ss(a M128, b M128) M128 { return a.BlendConstant(1, Mm_cmpord_ps(a, b)) }

func Mm_comieq_ss(a M128, b M128) int32 { return b2i(a.GetElem(0) == b.GetElem(0)) }

func Mm_comineq_ss(a M128, b M128) int32 { return b2i(a.GetElem(0) != b.GetElem(0)) }

func Mm_comilt_ss(a M128, b M128) int32 { return b2i(a.GetElem(0) < b.GetElem(0)) }

func Mm_comile_ss(a M128, b M128) int32 { return b2i(a.GetElem(0) <= b.GetElem(0)) }

func Mm_comigt_ss(a M128, b M128) int32 { return b2i(a.GetElem(0) > b.GetElem(0)) }

func Mm_comige_ss(a M128, b M128) int32 { return b2i(a.GetElem(0) >= b.GetElem(0)) }

func Mm_unpacklo_ps(a M128, b M128) M128 {
	return a.AsInt32x4().InterleaveLo(b.AsInt32x4()).AsFloat32x4()
}

func Mm_unpackhi_ps(a M128, b M128) M128 {
	return a.AsInt32x4().InterleaveHi(b.AsInt32x4()).AsFloat32x4()
}

func Mm_movelh_ps(a M128, b M128) M128 {
	return a.AsInt64x2().InterleaveLo(b.AsInt64x2()).AsFloat32x4()
}

func Mm_movehl_ps(a M128, b M128) M128 {
	return b.AsInt64x2().InterleaveHi(a.AsInt64x2()).AsFloat32x4()
}

func Mm_move_ss(a M128, b M128) M128 { return a.BlendConstant(1, b) }

func Mm_shuffle_ps(a M128, b M128, m uint8) M128 { return a.ShuffleConstant(m, b) }

func Mm_movemask_ps(a M128) int32 { return int32(a.SignBits()) }

func Mm_setzero_ps() M128 { return M128{} }

func Mm_set_ss(e float32) M128 { return M128{}.BlendConstant(1, M128{}.SetElem(0, e)) }

func Mm_set1_ps(e float32) M128 { return Float32x4Splat(e) }

func Mm_set_ps(d float32, c float32, b float32, a float32) M128 { return set4(a, b, c, d) }

func Mm_setr_ps(a float32, b float32, c float32, d float32) M128 { return set4(a, b, c, d) }

func Mm_cvtss_f32(a M128) float32 { return a.GetElem(0) }

func Mm_cvtss_si32(a M128) int32 { return a.RoundToInt32().GetElem(0) }

func Mm_cvttss_si32(a M128) int32 { return a.ConvertToInt32().GetElem(0) }

func Mm_cvttss_si64(a M128) int64 { return f64i64(float64(a.GetElem(0))) }

func Mm_cvtss_si64(a M128) int64 {
	return f64i64(M128d{}.SetElem(0, float64(a.GetElem(0))).Round().GetElem(0))
}

func Mm_cvtsi32_ss(a M128, b int32) M128 { return ss(a, float32(b)) }

func Mm_cvtsi64_ss(a M128, b int64) M128 { return ss(a, float32(b)) }

func Mm_add_pd(a M128d, b M128d) M128d { return a.Add(b) }

func Mm_sub_pd(a M128d, b M128d) M128d { return a.Sub(b) }

func Mm_mul_pd(a M128d, b M128d) M128d { return a.Mul(b) }

func Mm_div_pd(a M128d, b M128d) M128d { return a.Div(b) }

func Mm_min_pd(a M128d, b M128d) M128d { return a.Min(b) }

func Mm_max_pd(a M128d, b M128d) M128d { return a.Max(b) }

func Mm_sqrt_pd(a M128d) M128d { return a.Sqrt() }

func Mm_add_sd(a M128d, b M128d) M128d { return sd(a, a.GetElem(0)+b.GetElem(0)) }

func Mm_sub_sd(a M128d, b M128d) M128d { return sd(a, a.GetElem(0)-b.GetElem(0)) }

func Mm_mul_sd(a M128d, b M128d) M128d { return sd(a, a.GetElem(0)*b.GetElem(0)) }

func Mm_div_sd(a M128d, b M128d) M128d { return sd(a, a.GetElem(0)/b.GetElem(0)) }

func Mm_min_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, a.Min(b)) }

func Mm_max_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, a.Max(b)) }

func Mm_sqrt_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, b.Sqrt()) }

func Mm_and_pd(a M128d, b M128d) M128d { return a.AsInt64x2().And(b.AsInt64x2()).AsFloat64x2() }

func Mm_or_pd(a M128d, b M128d) M128d { return a.AsInt64x2().Or(b.AsInt64x2()).AsFloat64x2() }

func Mm_xor_pd(a M128d, b M128d) M128d { return a.AsInt64x2().Xor(b.AsInt64x2()).AsFloat64x2() }

func Mm_andnot_pd(a M128d, b M128d) M128d { return b.AsInt64x2().AndNot(a.AsInt64x2()).AsFloat64x2() }

func Mm_cmpeq_pd(a M128d, b M128d) M128d { return a.Equal(b).ToInt64x2().AsFloat64x2() }

func Mm_cmplt_pd(a M128d, b M128d) M128d { return a.Less(b).ToInt64x2().AsFloat64x2() }

func Mm_cmple_pd(a M128d, b M128d) M128d { return a.LessEqual(b).ToInt64x2().AsFloat64x2() }

func Mm_cmpgt_pd(a M128d, b M128d) M128d { return b.Less(a).ToInt64x2().AsFloat64x2() }

func Mm_cmpge_pd(a M128d, b M128d) M128d { return b.LessEqual(a).ToInt64x2().AsFloat64x2() }

func Mm_cmpneq_pd(a M128d, b M128d) M128d { return a.NotEqual(b).ToInt64x2().AsFloat64x2() }

func Mm_cmpnlt_pd(a M128d, b M128d) M128d { return Int64x2Not(a.Less(b).ToInt64x2()).AsFloat64x2() }

func Mm_cmpnle_pd(a M128d, b M128d) M128d {
	return Int64x2Not(a.LessEqual(b).ToInt64x2()).AsFloat64x2()
}

func Mm_cmpngt_pd(a M128d, b M128d) M128d { return Int64x2Not(b.Less(a).ToInt64x2()).AsFloat64x2() }

func Mm_cmpnge_pd(a M128d, b M128d) M128d {
	return Int64x2Not(b.LessEqual(a).ToInt64x2()).AsFloat64x2()
}

func Mm_cmpunord_pd(a M128d, b M128d) M128d { return a.IsNaN().Or(b.IsNaN()).ToInt64x2().AsFloat64x2() }

func Mm_cmpord_pd(a M128d, b M128d) M128d {
	return a.Equal(a).And(b.Equal(b)).ToInt64x2().AsFloat64x2()
}

func Mm_cmpeq_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpeq_pd(a, b)) }

func Mm_cmplt_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmplt_pd(a, b)) }

func Mm_cmple_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmple_pd(a, b)) }

func Mm_cmpgt_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpgt_pd(a, b)) }

func Mm_cmpge_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpge_pd(a, b)) }

func Mm_cmpneq_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpneq_pd(a, b)) }

func Mm_cmpnlt_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpnlt_pd(a, b)) }

func Mm_cmpnle_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpnle_pd(a, b)) }

func Mm_cmpngt_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpngt_pd(a, b)) }

func Mm_cmpnge_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpnge_pd(a, b)) }

func Mm_cmpunord_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpunord_pd(a, b)) }

func Mm_cmpord_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, Mm_cmpord_pd(a, b)) }

func Mm_comieq_sd(a M128d, b M128d) int32 { return b2i(a.GetElem(0) == b.GetElem(0)) }

func Mm_comineq_sd(a M128d, b M128d) int32 { return b2i(a.GetElem(0) != b.GetElem(0)) }

func Mm_comilt_sd(a M128d, b M128d) int32 { return b2i(a.GetElem(0) < b.GetElem(0)) }

func Mm_comile_sd(a M128d, b M128d) int32 { return b2i(a.GetElem(0) <= b.GetElem(0)) }

func Mm_comigt_sd(a M128d, b M128d) int32 { return b2i(a.GetElem(0) > b.GetElem(0)) }

func Mm_comige_sd(a M128d, b M128d) int32 { return b2i(a.GetElem(0) >= b.GetElem(0)) }

func Mm_unpacklo_pd(a M128d, b M128d) M128d {
	return a.AsInt64x2().InterleaveLo(b.AsInt64x2()).AsFloat64x2()
}

func Mm_unpackhi_pd(a M128d, b M128d) M128d {
	return a.AsInt64x2().InterleaveHi(b.AsInt64x2()).AsFloat64x2()
}

func Mm_move_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, b) }

func Mm_shuffle_pd(a M128d, b M128d, m uint8) M128d { return a.ShuffleConstant(m, b) }

func Mm_movemask_pd(a M128d) int32 { return int32(a.SignBits()) }

func Mm_setzero_pd() M128d { return M128d{} }

func Mm_set_sd(e float64) M128d { return M128d{}.BlendConstant(1, M128d{}.SetElem(0, e)) }

func Mm_set1_pd(e float64) M128d { return Float64x2Splat(e) }

func Mm_set_pd(b float64, a float64) M128d { return set2(a, b) }

func Mm_setr_pd(a float64, b float64) M128d { return set2(a, b) }

func Mm_cvtsd_f64(a M128d) float64 { return a.GetElem(0) }

func Mm_cvtsd_si32(a M128d) int32 { return a.RoundToInt32().GetElem(0) }

func Mm_cvttsd_si32(a M128d) int32 { return a.ConvertToInt32().GetElem(0) }

func Mm_cvtsd_si64(a M128d) int64 { return f64i64(a.Round().GetElem(0)) }

func Mm_cvttsd_si64(a M128d) int64 { return f64i64(a.GetElem(0)) }

func Mm_cvtsd_ss(a M128, b M128d) M128 { return ss(a, float32(b.GetElem(0))) }

func Mm_cvtss_sd(a M128d, b M128) M128d { return sd(a, float64(b.GetElem(0))) }

func Mm_cvtsi32_sd(a M128d, b int32) M128d { return sd(a, float64(b)) }

func Mm_cvtsi64_sd(a M128d, b int64) M128d { return sd(a, float64(b)) }

func Mm_cvtpd_ps(a M128d) M128 { return a.ConvertToFloat32() }

func Mm_cvtps_pd(a M128) M128d { return a.ConvertLo2ToFloat64() }

func Mm_cvtpd_epi32(a M128d) M128i { return a.RoundToInt32().AsInt64x2() }

func Mm_cvttpd_epi32(a M128d) M128i { return a.ConvertToInt32().AsInt64x2() }

func Mm_cvtepi32_pd(a M128i) M128d { return a.AsInt32x4().ConvertLo2ToFloat64() }

func Mm_cvtps_epi32(a M128) M128i { return a.RoundToInt32().AsInt64x2() }

func Mm_cvttps_epi32(a M128) M128i { return a.ConvertToInt32().AsInt64x2() }

func Mm_cvtepi32_ps(a M128i) M128 { return a.AsInt32x4().ConvertToFloat32() }

func Mm_castps_si128(a M128) M128i { return a.AsInt64x2() }

func Mm_castps_pd(a M128) M128d { return a.AsFloat64x2() }

func Mm_castpd_ps(a M128d) M128 { return a.AsFloat32x4() }

func Mm_castpd_si128(a M128d) M128i { return a.AsInt64x2() }

func Mm_castsi128_ps(a M128i) M128 { return a.AsFloat32x4() }

func Mm_castsi128_pd(a M128i) M128d { return a.AsFloat64x2() }

func Mm_add_epi8(a M128i, b M128i) M128i { return a.AsInt8x16().Add(b.AsInt8x16()).AsInt64x2() }

func Mm_add_epi16(a M128i, b M128i) M128i { return a.AsInt16x8().Add(b.AsInt16x8()).AsInt64x2() }

func Mm_add_epi32(a M128i, b M128i) M128i { return a.AsInt32x4().Add(b.AsInt32x4()).AsInt64x2() }

func Mm_add_epi64(a M128i, b M128i) M128i { return a.Add(b) }

func Mm_sub_epi8(a M128i, b M128i) M128i { return a.AsInt8x16().Sub(b.AsInt8x16()).AsInt64x2() }

func Mm_sub_epi16(a M128i, b M128i) M128i { return a.AsInt16x8().Sub(b.AsInt16x8()).AsInt64x2() }

func Mm_sub_epi32(a M128i, b M128i) M128i { return a.AsInt32x4().Sub(b.AsInt32x4()).AsInt64x2() }

func Mm_sub_epi64(a M128i, b M128i) M128i { return a.Sub(b) }

func Mm_adds_epi8(a M128i, b M128i) M128i {
	return a.AsInt8x16().AddSaturated(b.AsInt8x16()).AsInt64x2()
}

func Mm_adds_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().AddSaturated(b.AsInt16x8()).AsInt64x2()
}

func Mm_adds_epu8(a M128i, b M128i) M128i {
	return a.AsUint8x16().AddSaturated(b.AsUint8x16()).AsInt64x2()
}

func Mm_adds_epu16(a M128i, b M128i) M128i {
	return a.AsUint16x8().AddSaturated(b.AsUint16x8()).AsInt64x2()
}

func Mm_subs_epi8(a M128i, b M128i) M128i {
	return a.AsInt8x16().SubSaturated(b.AsInt8x16()).AsInt64x2()
}

func Mm_subs_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().SubSaturated(b.AsInt16x8()).AsInt64x2()
}

func Mm_subs_epu8(a M128i, b M128i) M128i {
	return a.AsUint8x16().SubSaturated(b.AsUint8x16()).AsInt64x2()
}

func Mm_subs_epu16(a M128i, b M128i) M128i {
	return a.AsUint16x8().SubSaturated(b.AsUint16x8()).AsInt64x2()
}

func Mm_mullo_epi16(a M128i, b M128i) M128i { return a.AsInt16x8().Mul(b.AsInt16x8()).AsInt64x2() }

func Mm_mulhi_epi16(a M128i, b M128i) M128i { return a.AsInt16x8().MulHigh(b.AsInt16x8()).AsInt64x2() }

func Mm_mulhi_epu16(a M128i, b M128i) M128i {
	return a.AsUint16x8().MulHigh(b.AsUint16x8()).AsInt64x2()
}

func Mm_mul_epu32(a M128i, b M128i) M128i {
	return a.AsUint32x4().MulWidenEven(b.AsUint32x4()).AsInt64x2()
}

func Mm_madd_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().DotProductPairs(b.AsInt16x8()).AsInt64x2()
}

func Mm_sad_epu8(a M128i, b M128i) M128i {
	return a.AsUint8x16().SumOf8AbsDiff(b.AsUint8x16()).AsInt64x2()
}

func Mm_avg_epu8(a M128i, b M128i) M128i { return a.AsUint8x16().Average(b.AsUint8x16()).AsInt64x2() }

func Mm_avg_epu16(a M128i, b M128i) M128i { return a.AsUint16x8().Average(b.AsUint16x8()).AsInt64x2() }

func Mm_min_epu8(a M128i, b M128i) M128i { return a.AsUint8x16().Min(b.AsUint8x16()).AsInt64x2() }

func Mm_max_epu8(a M128i, b M128i) M128i { return a.AsUint8x16().Max(b.AsUint8x16()).AsInt64x2() }

func Mm_min_epi16(a M128i, b M128i) M128i { return a.AsInt16x8().Min(b.AsInt16x8()).AsInt64x2() }

func Mm_max_epi16(a M128i, b M128i) M128i { return a.AsInt16x8().Max(b.AsInt16x8()).AsInt64x2() }

func Mm_and_si128(a M128i, b M128i) M128i { return a.And(b) }

func Mm_or_si128(a M128i, b M128i) M128i { return a.Or(b) }

func Mm_xor_si128(a M128i, b M128i) M128i { return a.Xor(b) }

func Mm_andnot_si128(a M128i, b M128i) M128i { return b.AndNot(a) }

func Mm_cmpeq_epi8(a M128i, b M128i) M128i {
	return a.AsInt8x16().Equal(b.AsInt8x16()).ToInt8x16().AsInt64x2()
}

func Mm_cmpeq_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().Equal(b.AsInt16x8()).ToInt16x8().AsInt64x2()
}

func Mm_cmpeq_epi32(a M128i, b M128i) M128i {
	return a.AsInt32x4().Equal(b.AsInt32x4()).ToInt32x4().AsInt64x2()
}

func Mm_cmpgt_epi8(a M128i, b M128i) M128i {
	return a.AsInt8x16().Greater(b.AsInt8x16()).ToInt8x16().AsInt64x2()
}

func Mm_cmpgt_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().Greater(b.AsInt16x8()).ToInt16x8().AsInt64x2()
}

func Mm_cmpgt_epi32(a M128i, b M128i) M128i {
	return a.AsInt32x4().Greater(b.AsInt32x4()).ToInt32x4().AsInt64x2()
}

func Mm_cmplt_epi8(a M128i, b M128i) M128i {
	return b.AsInt8x16().Greater(a.AsInt8x16()).ToInt8x16().AsInt64x2()
}

func Mm_cmplt_epi16(a M128i, b M128i) M128i {
	return b.AsInt16x8().Greater(a.AsInt16x8()).ToInt16x8().AsInt64x2()
}

func Mm_cmplt_epi32(a M128i, b M128i) M128i {
	return b.AsInt32x4().Greater(a.AsInt32x4()).ToInt32x4().AsInt64x2()
}

func Mm_slli_epi16(a M128i, n int32) M128i {
	return a.AsInt16x8().ShiftAllLeft(uint64(uint32(n))).AsInt64x2()
}

func Mm_slli_epi32(a M128i, n int32) M128i {
	return a.AsInt32x4().ShiftAllLeft(uint64(uint32(n))).AsInt64x2()
}

func Mm_slli_epi64(a M128i, n int32) M128i { return a.ShiftAllLeft(uint64(uint32(n))) }

func Mm_srli_epi16(a M128i, n int32) M128i {
	return a.AsUint16x8().ShiftAllRight(uint64(uint32(n))).AsInt64x2()
}

func Mm_srli_epi32(a M128i, n int32) M128i {
	return a.AsUint32x4().ShiftAllRight(uint64(uint32(n))).AsInt64x2()
}

func Mm_srli_epi64(a M128i, n int32) M128i {
	return a.AsUint64x2().ShiftAllRight(uint64(uint32(n))).AsInt64x2()
}

func Mm_srai_epi16(a M128i, n int32) M128i {
	return a.AsInt16x8().ShiftAllRight(uint64(uint32(n))).AsInt64x2()
}

func Mm_srai_epi32(a M128i, n int32) M128i {
	return a.AsInt32x4().ShiftAllRight(uint64(uint32(n))).AsInt64x2()
}

func Mm_sll_epi16(a M128i, n M128i) M128i {
	return a.AsInt16x8().ShiftAllLeft(uint64(n.GetElem(0))).AsInt64x2()
}

func Mm_sll_epi32(a M128i, n M128i) M128i {
	return a.AsInt32x4().ShiftAllLeft(uint64(n.GetElem(0))).AsInt64x2()
}

func Mm_sll_epi64(a M128i, n M128i) M128i { return a.ShiftAllLeft(uint64(n.GetElem(0))) }

func Mm_srl_epi16(a M128i, n M128i) M128i {
	return a.AsUint16x8().ShiftAllRight(uint64(n.GetElem(0))).AsInt64x2()
}

func Mm_srl_epi32(a M128i, n M128i) M128i {
	return a.AsUint32x4().ShiftAllRight(uint64(n.GetElem(0))).AsInt64x2()
}

func Mm_srl_epi64(a M128i, n M128i) M128i {
	return a.AsUint64x2().ShiftAllRight(uint64(n.GetElem(0))).AsInt64x2()
}

func Mm_sra_epi16(a M128i, n M128i) M128i {
	return a.AsInt16x8().ShiftAllRight(uint64(n.GetElem(0))).AsInt64x2()
}

func Mm_sra_epi32(a M128i, n M128i) M128i {
	return a.AsInt32x4().ShiftAllRight(uint64(n.GetElem(0))).AsInt64x2()
}

func Mm_mm_alignr(a M128i, b M128i, n uint8) M128i {
	return a.AsUint8x16().ConcatShiftBytesRight(b.AsUint8x16(), uint64(n)).AsInt64x2()
}

func Mm_packs_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().SaturateToInt8Concat(b.AsInt16x8()).AsInt64x2()
}

func Mm_packs_epi32(a M128i, b M128i) M128i {
	return a.AsInt32x4().SaturateToInt16Concat(b.AsInt32x4()).AsInt64x2()
}

func Mm_packus_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().SaturateToUint8Concat(b.AsInt16x8()).AsInt64x2()
}

func Mm_unpacklo_epi8(a M128i, b M128i) M128i {
	return a.AsInt8x16().InterleaveLo(b.AsInt8x16()).AsInt64x2()
}

func Mm_unpacklo_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().InterleaveLo(b.AsInt16x8()).AsInt64x2()
}

func Mm_unpacklo_epi32(a M128i, b M128i) M128i {
	return a.AsInt32x4().InterleaveLo(b.AsInt32x4()).AsInt64x2()
}

func Mm_unpacklo_epi64(a M128i, b M128i) M128i { return a.InterleaveLo(b) }

func Mm_unpackhi_epi8(a M128i, b M128i) M128i {
	return a.AsInt8x16().InterleaveHi(b.AsInt8x16()).AsInt64x2()
}

func Mm_unpackhi_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().InterleaveHi(b.AsInt16x8()).AsInt64x2()
}

func Mm_unpackhi_epi32(a M128i, b M128i) M128i {
	return a.AsInt32x4().InterleaveHi(b.AsInt32x4()).AsInt64x2()
}

func Mm_unpackhi_epi64(a M128i, b M128i) M128i { return a.InterleaveHi(b) }

func Mm_shuffle_epi32(a M128i, m uint8) M128i { return a.AsInt32x4().PermuteConstant(m).AsInt64x2() }

func Mm_shufflelo_epi16(a M128i, m uint8) M128i {
	return a.AsInt16x8().PermuteLoConstant(m).AsInt64x2()
}

func Mm_shufflehi_epi16(a M128i, m uint8) M128i {
	return a.AsInt16x8().PermuteHiConstant(m).AsInt64x2()
}

func Mm_movemask_epi8(a M128i) int32 { return int32(a.AsInt8x16().SignBits()) }

func Mm_extract_epi16(a M128i, n uint8) int32 { return int32(a.AsUint16x8().GetElem(n & 7)) }

func Mm_insert_epi16(a M128i, e int32, n uint8) M128i {
	return a.AsInt16x8().SetElem(n&7, int16(e)).AsInt64x2()
}

func Mm_setzero_si128() M128i { return M128i{} }

func Mm_set1_epi8(e int8) M128i { return Int8x16Splat(e).AsInt64x2() }

func Mm_set1_epi16(e int16) M128i { return Int16x8Splat(e).AsInt64x2() }

func Mm_set1_epi32(e int32) M128i { return Int32x4Splat(e).AsInt64x2() }

func Mm_set1_epi64x(e int64) M128i { return Int64x2Splat(e) }

func Mm_set_epi64x(b int64, a int64) M128i { return M128i{}.SetElem(0, a).SetElem(1, b) }

func Mm_cvtsi32_si128(a int32) M128i { return M128i{}.SetElem(0, int64(uint32(a))) }

func Mm_cvtsi64_si128(a int64) M128i { return M128i{}.SetElem(0, a) }

func Mm_cvtsi128_si32(a M128i) int32 { return a.AsInt32x4().GetElem(0) }

func Mm_cvtsi128_si64(a M128i) int64 { return a.GetElem(0) }

func Mm_move_epi64(a M128i) M128i { return M128i{}.InterleaveLo(a).InterleaveHi(M128i{}) }

func Mm_addsub_ps(a M128, b M128) M128 { return a.AddOddSubEven(b) }

func Mm_addsub_pd(a M128d, b M128d) M128d { return a.AddOddSubEven(b) }

func Mm_hadd_ps(a M128, b M128) M128 { return a.ConcatAddPairs(b) }

func Mm_hadd_pd(a M128d, b M128d) M128d { return a.ConcatAddPairs(b) }

func Mm_hsub_ps(a M128, b M128) M128 { return a.ConcatSubPairs(b) }

func Mm_hsub_pd(a M128d, b M128d) M128d { return a.ConcatSubPairs(b) }

func Mm_movehdup_ps(a M128) M128 { return a.AsInt32x4().PermuteConstant(0xf5).AsFloat32x4() }

func Mm_moveldup_ps(a M128) M128 { return a.AsInt32x4().PermuteConstant(0xa0).AsFloat32x4() }

func Mm_movedup_pd(a M128d) M128d { return a.AsInt64x2().InterleaveLo(a.AsInt64x2()).AsFloat64x2() }

func Mm_abs_epi8(a M128i) M128i { return a.AsInt8x16().Abs().AsInt64x2() }

func Mm_abs_epi16(a M128i) M128i { return a.AsInt16x8().Abs().AsInt64x2() }

func Mm_abs_epi32(a M128i) M128i { return a.AsInt32x4().Abs().AsInt64x2() }

func Mm_shuffle_epi8(a M128i, b M128i) M128i {
	return a.AsInt8x16().PermuteOrZero(b.AsInt8x16()).AsInt64x2()
}

func Mm_maddubs_epi16(a M128i, b M128i) M128i {
	return a.AsUint8x16().DotProductPairsSaturated(b.AsInt8x16()).AsInt64x2()
}

func Mm_mulhrs_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().MulHighRounded(b.AsInt16x8()).AsInt64x2()
}

func Mm_sign_epi8(a M128i, b M128i) M128i { return a.AsInt8x16().MulSign(b.AsInt8x16()).AsInt64x2() }

func Mm_sign_epi16(a M128i, b M128i) M128i { return a.AsInt16x8().MulSign(b.AsInt16x8()).AsInt64x2() }

func Mm_sign_epi32(a M128i, b M128i) M128i { return a.AsInt32x4().MulSign(b.AsInt32x4()).AsInt64x2() }

func Mm_hadd_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().ConcatAddPairs(b.AsInt16x8()).AsInt64x2()
}

func Mm_hadd_epi32(a M128i, b M128i) M128i {
	return a.AsInt32x4().ConcatAddPairs(b.AsInt32x4()).AsInt64x2()
}

func Mm_hadds_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().ConcatAddPairsSaturated(b.AsInt16x8()).AsInt64x2()
}

func Mm_hsub_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().ConcatSubPairs(b.AsInt16x8()).AsInt64x2()
}

func Mm_hsub_epi32(a M128i, b M128i) M128i {
	return a.AsInt32x4().ConcatSubPairs(b.AsInt32x4()).AsInt64x2()
}

func Mm_hsubs_epi16(a M128i, b M128i) M128i {
	return a.AsInt16x8().ConcatSubPairsSaturated(b.AsInt16x8()).AsInt64x2()
}

func Mm_blend_ps(a M128, b M128, m uint8) M128 { return a.BlendConstant(m, b) }

func Mm_blend_pd(a M128d, b M128d, m uint8) M128d { return a.BlendConstant(m, b) }

func Mm_blend_epi16(a M128i, b M128i, m uint8) M128i {
	return a.AsInt16x8().BlendConstant(m, b.AsInt16x8()).AsInt64x2()
}

func Mm_blendv_ps(a M128, b M128, m M128) M128 { return b.IfElse(m.AsInt32x4().Less(Int32x4{}), a) }

func Mm_blendv_pd(a M128d, b M128d, m M128d) M128d { return b.IfElse(m.AsInt64x2().Less(M128i{}), a) }

func Mm_blendv_epi8(a M128i, b M128i, m M128i) M128i {
	return b.AsInt8x16().IfElse(m.AsInt8x16().Less(Int8x16{}), a.AsInt8x16()).AsInt64x2()
}

func Mm_dp_ps(a M128, b M128, m uint8) M128 { return a.DotProductConstant(m, b) }

func Mm_dp_pd(a M128d, b M128d, m uint8) M128d { return a.DotProductConstant(m, b) }

func Mm_insert_ps(a M128, b M128, m uint8) M128 { return a.InsertConstant(m, b) }

func Mm_extract_ps(a M128, n uint8) int32 { return a.AsInt32x4().GetElem(n & 3) }

func Mm_extract_epi8(a M128i, n uint8) int32 { return int32(a.AsUint8x16().GetElem(n & 15)) }

func Mm_extract_epi32(a M128i, n uint8) int32 { return a.AsInt32x4().GetElem(n & 3) }

func Mm_extract_epi64(a M128i, n uint8) int64 { return a.GetElem(n & 1) }

func Mm_insert_epi8(a M128i, e int32, n uint8) M128i {
	return a.AsInt8x16().SetElem(n&15, int8(e)).AsInt64x2()
}

func Mm_insert_epi32(a M128i, e int32, n uint8) M128i {
	return a.AsInt32x4().SetElem(n&3, e).AsInt64x2()
}

func Mm_insert_epi64(a M128i, e int64, n uint8) M128i { return a.SetElem(n&1, e) }

func Mm_cmpeq_epi64(a M128i, b M128i) M128i { return a.Equal(b).ToInt64x2() }

func Mm_max_epi8(a M128i, b M128i) M128i { return a.AsInt8x16().Max(b.AsInt8x16()).AsInt64x2() }

func Mm_min_epi8(a M128i, b M128i) M128i { return a.AsInt8x16().Min(b.AsInt8x16()).AsInt64x2() }

func Mm_max_epu16(a M128i, b M128i) M128i { return a.AsUint16x8().Max(b.AsUint16x8()).AsInt64x2() }

func Mm_min_epu16(a M128i, b M128i) M128i { return a.AsUint16x8().Min(b.AsUint16x8()).AsInt64x2() }

func Mm_max_epi32(a M128i, b M128i) M128i { return a.AsInt32x4().Max(b.AsInt32x4()).AsInt64x2() }

func Mm_min_epi32(a M128i, b M128i) M128i { return a.AsInt32x4().Min(b.AsInt32x4()).AsInt64x2() }

func Mm_max_epu32(a M128i, b M128i) M128i { return a.AsUint32x4().Max(b.AsUint32x4()).AsInt64x2() }

func Mm_min_epu32(a M128i, b M128i) M128i { return a.AsUint32x4().Min(b.AsUint32x4()).AsInt64x2() }

func Mm_mullo_epi32(a M128i, b M128i) M128i { return a.AsInt32x4().Mul(b.AsInt32x4()).AsInt64x2() }

func Mm_mul_epi32(a M128i, b M128i) M128i { return a.AsInt32x4().MulWidenEven(b.AsInt32x4()) }

func Mm_packus_epi32(a M128i, b M128i) M128i {
	return a.AsInt32x4().SaturateToUint16Concat(b.AsInt32x4()).AsInt64x2()
}

func Mm_minpos_epu16(a M128i) M128i { return a.AsUint16x8().MinPos().AsInt64x2() }

func Mm_mpsadbw_epu8(a M128i, b M128i, m uint8) M128i {
	return a.AsUint8x16().SumAbsDiffsConstant(m, b.AsUint8x16()).AsInt64x2()
}

func Mm_round_ps(a M128, m uint8) M128 { return a.RoundConstant(m) }

func Mm_round_pd(a M128d, m uint8) M128d { return a.RoundConstant(m) }

func Mm_round_ss(a M128, b M128, m uint8) M128 { return a.BlendConstant(1, b.RoundConstant(m)) }

func Mm_round_sd(a M128d, b M128d, m uint8) M128d { return a.BlendConstant(1, b.RoundConstant(m)) }

func Mm_floor_ps(a M128) M128 { return a.Floor() }

func Mm_ceil_ps(a M128) M128 { return a.Ceil() }

func Mm_floor_pd(a M128d) M128d { return a.Floor() }

func Mm_ceil_pd(a M128d) M128d { return a.Ceil() }

func Mm_floor_ss(a M128, b M128) M128 { return a.BlendConstant(1, b.Floor()) }

func Mm_ceil_ss(a M128, b M128) M128 { return a.BlendConstant(1, b.Ceil()) }

func Mm_floor_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, b.Floor()) }

func Mm_ceil_sd(a M128d, b M128d) M128d { return a.BlendConstant(1, b.Ceil()) }

func Mm_cvtepi8_epi16(a M128i) M128i { return a.AsInt8x16().ExtendLo8ToInt16().AsInt64x2() }

func Mm_cvtepi8_epi32(a M128i) M128i { return a.AsInt8x16().ExtendLo4ToInt32().AsInt64x2() }

func Mm_cvtepi8_epi64(a M128i) M128i { return a.AsInt8x16().ExtendLo2ToInt64() }

func Mm_cvtepi16_epi32(a M128i) M128i { return a.AsInt16x8().ExtendLo4ToInt32().AsInt64x2() }

func Mm_cvtepi16_epi64(a M128i) M128i { return a.AsInt16x8().ExtendLo2ToInt64() }

func Mm_cvtepi32_epi64(a M128i) M128i { return a.AsInt32x4().ExtendLo2ToInt64() }

func Mm_cvtepu8_epi16(a M128i) M128i { return a.AsUint8x16().ExtendLo8ToUint16().AsInt64x2() }

func Mm_cvtepu8_epi32(a M128i) M128i { return a.AsUint8x16().ExtendLo4ToUint32().AsInt64x2() }

func Mm_cvtepu8_epi64(a M128i) M128i { return a.AsUint8x16().ExtendLo2ToUint64().AsInt64x2() }

func Mm_cvtepu16_epi32(a M128i) M128i { return a.AsUint16x8().ExtendLo4ToUint32().AsInt64x2() }

func Mm_cvtepu16_epi64(a M128i) M128i { return a.AsUint16x8().ExtendLo2ToUint64().AsInt64x2() }

func Mm_cvtepu32_epi64(a M128i) M128i { return a.AsUint32x4().ExtendLo2ToUint64().AsInt64x2() }

func Mm_testz_si128(a M128i, b M128i) int32 { return b2i(a.And(b).IsZero()) }

func Mm_testc_si128(a M128i, b M128i) int32 { return b2i(b.AndNot(a).IsZero()) }

func Mm_testnzc_si128(a M128i, b M128i) int32 {
	return b2i(!a.And(b).IsZero() && !b.AndNot(a).IsZero())
}

func Mm_cmpgt_epi64(a M128i, b M128i) M128i { return a.Greater(b).ToInt64x2() }

func Mm_crc32_u8(c uint32, v uint8) uint32 { return crc8(c, v) }

func Mm_crc32_u16(c uint32, v uint16) uint32 { return crc8(crc8(c, uint8(v)), uint8(v>>8)) }

func Mm_crc32_u32(c uint32, v uint32) uint32 { return uint32(crc64(c, uint64(v), 4)) }

func Mm_crc32_u64(c uint64, v uint64) uint64 { return uint64(crc64(uint32(c), v, 8)) }

func Mm_popcnt_u32(a uint32) int32 { return int32(bits.OnesCount32(a)) }

func Mm_popcnt_u64(a uint64) int64 { return int64(bits.OnesCount64(a)) }
