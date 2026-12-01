// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.simd && amd64

package simd

import (
	"simd/archsimd"
	"unsafe"
)

// The operators of GCC's vectors. Those that no instruction of AVX's is
// for are made of the elements.

type (
	Int8x16   = archsimd.Int8x16
	Int16x8   = archsimd.Int16x8
	Int32x4   = archsimd.Int32x4
	Int64x2   = archsimd.Int64x2
	Uint8x16  = archsimd.Uint8x16
	Uint16x8  = archsimd.Uint16x8
	Uint32x4  = archsimd.Uint32x4
	Uint64x2  = archsimd.Uint64x2
	Float32x4 = archsimd.Float32x4
	Float64x2 = archsimd.Float64x2
)

func Int8x16Zero() Int8x16 { return Int8x16{} }

func Int8x16Set(e0, e1, e2, e3, e4, e5, e6, e7, e8, e9, e10, e11, e12, e13, e14, e15 int8) Int8x16 {
	return *(*Int8x16)(unsafe.Pointer(&[16]int8{e0, e1, e2, e3, e4, e5, e6, e7, e8, e9, e10, e11, e12, e13, e14, e15}))
}

func Int8x16Get(x Int8x16, i uint8) int8 { return (*[16]int8)(unsafe.Pointer(&x))[i&15] }

func Int8x16Splat(e int8) Int8x16 { return Int8x16{}.SetElem(0, e).PermuteOrZero(Int8x16{}) }

func Int8x16AsInt16x8(x Int8x16) Int16x8 { return x.AsInt16x8() }

func Int8x16AsInt32x4(x Int8x16) Int32x4 { return x.AsInt32x4() }

func Int8x16AsInt64x2(x Int8x16) Int64x2 { return x.AsInt64x2() }

func Int8x16AsUint8x16(x Int8x16) Uint8x16 { return x.AsUint8x16() }

func Int8x16AsUint16x8(x Int8x16) Uint16x8 { return x.AsUint16x8() }

func Int8x16AsUint32x4(x Int8x16) Uint32x4 { return x.AsUint32x4() }

func Int8x16AsUint64x2(x Int8x16) Uint64x2 { return x.AsUint64x2() }

func Int8x16AsFloat32x4(x Int8x16) Float32x4 { return x.AsFloat32x4() }

func Int8x16AsFloat64x2(x Int8x16) Float64x2 { return x.AsFloat64x2() }

func Int8x16Add(x, y Int8x16) Int8x16 { return x.Add(y) }

func Int8x16Sub(x, y Int8x16) Int8x16 { return x.Sub(y) }

func Int8x16Mul(x, y Int8x16) Int8x16 {
	a, b := (*[16]int8)(unsafe.Pointer(&x)), (*[16]int8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] * b[i]
	}
	return x
}

func Int8x16Div(x, y Int8x16) Int8x16 {
	a, b := (*[16]int8)(unsafe.Pointer(&x)), (*[16]int8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] / b[i]
	}
	return x
}

func Int8x16Rem(x, y Int8x16) Int8x16 {
	a, b := (*[16]int8)(unsafe.Pointer(&x)), (*[16]int8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] % b[i]
	}
	return x
}

func Int8x16And(x, y Int8x16) Int8x16 { return x.And(y) }

func Int8x16Or(x, y Int8x16) Int8x16 { return x.Or(y) }

func Int8x16Xor(x, y Int8x16) Int8x16 { return x.Xor(y) }

func Int8x16Shl(x, y Int8x16) Int8x16 {
	a, b := (*[16]int8)(unsafe.Pointer(&x)), (*[16]int8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] << (uint64(b[i]) & 63)
	}
	return x
}

func Int8x16Shr(x, y Int8x16) Int8x16 {
	a, b := (*[16]int8)(unsafe.Pointer(&x)), (*[16]int8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] >> (uint64(b[i]) & 63)
	}
	return x
}

func Int8x16Neg(x Int8x16) Int8x16 { return Int8x16{}.Sub(x) }

func Int8x16Not(x Int8x16) Int8x16 {
	return x.Xor(Int8x16{}.AsInt32x4().Equal(Int32x4{}).ToInt32x4().AsInt8x16())
}

func Int8x16Eq(x, y Int8x16) Int8x16 { return x.Equal(y).ToInt8x16() }

func Int8x16Ne(x, y Int8x16) Int8x16 { return Int8x16Not(x.Equal(y).ToInt8x16()) }

func Int8x16Lt(x, y Int8x16) Int8x16 { return y.Greater(x).ToInt8x16() }

func Int8x16Le(x, y Int8x16) Int8x16 { return Int8x16Not(x.Greater(y).ToInt8x16()) }

func Int8x16Gt(x, y Int8x16) Int8x16 { return x.Greater(y).ToInt8x16() }

func Int8x16Ge(x, y Int8x16) Int8x16 { return Int8x16Not(y.Greater(x).ToInt8x16()) }

func Int16x8Zero() Int16x8 { return Int16x8{} }

func Int16x8Set(e0, e1, e2, e3, e4, e5, e6, e7 int16) Int16x8 {
	return *(*Int16x8)(unsafe.Pointer(&[8]int16{e0, e1, e2, e3, e4, e5, e6, e7}))
}

func Int16x8Get(x Int16x8, i uint8) int16 { return (*[8]int16)(unsafe.Pointer(&x))[i&7] }

func Int16x8Splat(e int16) Int16x8 {
	v := Int16x8{}.SetElem(0, e).PermuteScalarsLo(0, 0, 0, 0).AsInt64x2()
	return v.InterleaveLo(v).AsInt16x8()
}

func Int16x8AsInt8x16(x Int16x8) Int8x16 { return x.AsInt8x16() }

func Int16x8AsInt32x4(x Int16x8) Int32x4 { return x.AsInt32x4() }

func Int16x8AsInt64x2(x Int16x8) Int64x2 { return x.AsInt64x2() }

func Int16x8AsUint8x16(x Int16x8) Uint8x16 { return x.AsUint8x16() }

func Int16x8AsUint16x8(x Int16x8) Uint16x8 { return x.AsUint16x8() }

func Int16x8AsUint32x4(x Int16x8) Uint32x4 { return x.AsUint32x4() }

func Int16x8AsUint64x2(x Int16x8) Uint64x2 { return x.AsUint64x2() }

func Int16x8AsFloat32x4(x Int16x8) Float32x4 { return x.AsFloat32x4() }

func Int16x8AsFloat64x2(x Int16x8) Float64x2 { return x.AsFloat64x2() }

func Int16x8Add(x, y Int16x8) Int16x8 { return x.Add(y) }

func Int16x8Sub(x, y Int16x8) Int16x8 { return x.Sub(y) }

func Int16x8Mul(x, y Int16x8) Int16x8 { return x.Mul(y) }

func Int16x8Div(x, y Int16x8) Int16x8 {
	a, b := (*[8]int16)(unsafe.Pointer(&x)), (*[8]int16)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] / b[i]
	}
	return x
}

func Int16x8Rem(x, y Int16x8) Int16x8 {
	a, b := (*[8]int16)(unsafe.Pointer(&x)), (*[8]int16)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] % b[i]
	}
	return x
}

func Int16x8And(x, y Int16x8) Int16x8 { return x.And(y) }

func Int16x8Or(x, y Int16x8) Int16x8 { return x.Or(y) }

func Int16x8Xor(x, y Int16x8) Int16x8 { return x.Xor(y) }

func Int16x8Shl(x, y Int16x8) Int16x8 {
	a, b := (*[8]int16)(unsafe.Pointer(&x)), (*[8]int16)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] << (uint64(b[i]) & 63)
	}
	return x
}

func Int16x8Shr(x, y Int16x8) Int16x8 {
	a, b := (*[8]int16)(unsafe.Pointer(&x)), (*[8]int16)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] >> (uint64(b[i]) & 63)
	}
	return x
}

func Int16x8Neg(x Int16x8) Int16x8 { return Int16x8{}.Sub(x) }

func Int16x8Not(x Int16x8) Int16x8 {
	return x.Xor(Int16x8{}.AsInt32x4().Equal(Int32x4{}).ToInt32x4().AsInt16x8())
}

func Int16x8Eq(x, y Int16x8) Int16x8 { return x.Equal(y).ToInt16x8() }

func Int16x8Ne(x, y Int16x8) Int16x8 { return Int16x8Not(x.Equal(y).ToInt16x8()) }

func Int16x8Lt(x, y Int16x8) Int16x8 { return y.Greater(x).ToInt16x8() }

func Int16x8Le(x, y Int16x8) Int16x8 { return Int16x8Not(x.Greater(y).ToInt16x8()) }

func Int16x8Gt(x, y Int16x8) Int16x8 { return x.Greater(y).ToInt16x8() }

func Int16x8Ge(x, y Int16x8) Int16x8 { return Int16x8Not(y.Greater(x).ToInt16x8()) }

func Int32x4Zero() Int32x4 { return Int32x4{} }

func Int32x4Set(e0, e1, e2, e3 int32) Int32x4 {
	return *(*Int32x4)(unsafe.Pointer(&[4]int32{e0, e1, e2, e3}))
}

func Int32x4Get(x Int32x4, i uint8) int32 { return (*[4]int32)(unsafe.Pointer(&x))[i&3] }

func Int32x4Splat(e int32) Int32x4 { return Int32x4{}.SetElem(0, e).PermuteScalars(0, 0, 0, 0) }

func Int32x4AsInt8x16(x Int32x4) Int8x16 { return x.AsInt8x16() }

func Int32x4AsInt16x8(x Int32x4) Int16x8 { return x.AsInt16x8() }

func Int32x4AsInt64x2(x Int32x4) Int64x2 { return x.AsInt64x2() }

func Int32x4AsUint8x16(x Int32x4) Uint8x16 { return x.AsUint8x16() }

func Int32x4AsUint16x8(x Int32x4) Uint16x8 { return x.AsUint16x8() }

func Int32x4AsUint32x4(x Int32x4) Uint32x4 { return x.AsUint32x4() }

func Int32x4AsUint64x2(x Int32x4) Uint64x2 { return x.AsUint64x2() }

func Int32x4AsFloat32x4(x Int32x4) Float32x4 { return x.AsFloat32x4() }

func Int32x4AsFloat64x2(x Int32x4) Float64x2 { return x.AsFloat64x2() }

func Int32x4Add(x, y Int32x4) Int32x4 { return x.Add(y) }

func Int32x4Sub(x, y Int32x4) Int32x4 { return x.Sub(y) }

func Int32x4Mul(x, y Int32x4) Int32x4 { return x.Mul(y) }

func Int32x4Div(x, y Int32x4) Int32x4 {
	a, b := (*[4]int32)(unsafe.Pointer(&x)), (*[4]int32)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] / b[i]
	}
	return x
}

func Int32x4Rem(x, y Int32x4) Int32x4 {
	a, b := (*[4]int32)(unsafe.Pointer(&x)), (*[4]int32)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] % b[i]
	}
	return x
}

func Int32x4And(x, y Int32x4) Int32x4 { return x.And(y) }

func Int32x4Or(x, y Int32x4) Int32x4 { return x.Or(y) }

func Int32x4Xor(x, y Int32x4) Int32x4 { return x.Xor(y) }

func Int32x4Shl(x, y Int32x4) Int32x4 {
	a, b := (*[4]int32)(unsafe.Pointer(&x)), (*[4]int32)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] << (uint64(b[i]) & 63)
	}
	return x
}

func Int32x4Shr(x, y Int32x4) Int32x4 {
	a, b := (*[4]int32)(unsafe.Pointer(&x)), (*[4]int32)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] >> (uint64(b[i]) & 63)
	}
	return x
}

func Int32x4Neg(x Int32x4) Int32x4 { return Int32x4{}.Sub(x) }

func Int32x4Not(x Int32x4) Int32x4 { return x.Xor(Int32x4{}.Equal(Int32x4{}).ToInt32x4()) }

func Int32x4Eq(x, y Int32x4) Int32x4 { return x.Equal(y).ToInt32x4() }

func Int32x4Ne(x, y Int32x4) Int32x4 { return Int32x4Not(x.Equal(y).ToInt32x4()) }

func Int32x4Lt(x, y Int32x4) Int32x4 { return y.Greater(x).ToInt32x4() }

func Int32x4Le(x, y Int32x4) Int32x4 { return Int32x4Not(x.Greater(y).ToInt32x4()) }

func Int32x4Gt(x, y Int32x4) Int32x4 { return x.Greater(y).ToInt32x4() }

func Int32x4Ge(x, y Int32x4) Int32x4 { return Int32x4Not(y.Greater(x).ToInt32x4()) }

func Int64x2Zero() Int64x2 { return Int64x2{} }

func Int64x2Set(e0, e1 int64) Int64x2 { return *(*Int64x2)(unsafe.Pointer(&[2]int64{e0, e1})) }

func Int64x2Get(x Int64x2, i uint8) int64 { return (*[2]int64)(unsafe.Pointer(&x))[i&1] }

func Int64x2Splat(e int64) Int64x2 { v := Int64x2{}.SetElem(0, e); return v.InterleaveLo(v) }

func Int64x2AsInt8x16(x Int64x2) Int8x16 { return x.AsInt8x16() }

func Int64x2AsInt16x8(x Int64x2) Int16x8 { return x.AsInt16x8() }

func Int64x2AsInt32x4(x Int64x2) Int32x4 { return x.AsInt32x4() }

func Int64x2AsUint8x16(x Int64x2) Uint8x16 { return x.AsUint8x16() }

func Int64x2AsUint16x8(x Int64x2) Uint16x8 { return x.AsUint16x8() }

func Int64x2AsUint32x4(x Int64x2) Uint32x4 { return x.AsUint32x4() }

func Int64x2AsUint64x2(x Int64x2) Uint64x2 { return x.AsUint64x2() }

func Int64x2AsFloat32x4(x Int64x2) Float32x4 { return x.AsFloat32x4() }

func Int64x2AsFloat64x2(x Int64x2) Float64x2 { return x.AsFloat64x2() }

func Int64x2Add(x, y Int64x2) Int64x2 { return x.Add(y) }

func Int64x2Sub(x, y Int64x2) Int64x2 { return x.Sub(y) }

func Int64x2Mul(x, y Int64x2) Int64x2 {
	a, b := (*[2]int64)(unsafe.Pointer(&x)), (*[2]int64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] * b[i]
	}
	return x
}

func Int64x2Div(x, y Int64x2) Int64x2 {
	a, b := (*[2]int64)(unsafe.Pointer(&x)), (*[2]int64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] / b[i]
	}
	return x
}

func Int64x2Rem(x, y Int64x2) Int64x2 {
	a, b := (*[2]int64)(unsafe.Pointer(&x)), (*[2]int64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] % b[i]
	}
	return x
}

func Int64x2And(x, y Int64x2) Int64x2 { return x.And(y) }

func Int64x2Or(x, y Int64x2) Int64x2 { return x.Or(y) }

func Int64x2Xor(x, y Int64x2) Int64x2 { return x.Xor(y) }

func Int64x2Shl(x, y Int64x2) Int64x2 {
	a, b := (*[2]int64)(unsafe.Pointer(&x)), (*[2]int64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] << (uint64(b[i]) & 63)
	}
	return x
}

func Int64x2Shr(x, y Int64x2) Int64x2 {
	a, b := (*[2]int64)(unsafe.Pointer(&x)), (*[2]int64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] >> (uint64(b[i]) & 63)
	}
	return x
}

func Int64x2Neg(x Int64x2) Int64x2 { return Int64x2{}.Sub(x) }

func Int64x2Not(x Int64x2) Int64x2 {
	return x.Xor(Int64x2{}.AsInt32x4().Equal(Int32x4{}).ToInt32x4().AsInt64x2())
}

func Int64x2Eq(x, y Int64x2) Int64x2 { return x.Equal(y).ToInt64x2() }

func Int64x2Ne(x, y Int64x2) Int64x2 { return Int64x2Not(x.Equal(y).ToInt64x2()) }

func Int64x2Lt(x, y Int64x2) Int64x2 { return y.Greater(x).ToInt64x2() }

func Int64x2Le(x, y Int64x2) Int64x2 { return Int64x2Not(x.Greater(y).ToInt64x2()) }

func Int64x2Gt(x, y Int64x2) Int64x2 { return x.Greater(y).ToInt64x2() }

func Int64x2Ge(x, y Int64x2) Int64x2 { return Int64x2Not(y.Greater(x).ToInt64x2()) }

func Uint8x16Zero() Uint8x16 { return Uint8x16{} }

func Uint8x16Set(e0, e1, e2, e3, e4, e5, e6, e7, e8, e9, e10, e11, e12, e13, e14, e15 uint8) Uint8x16 {
	return *(*Uint8x16)(unsafe.Pointer(&[16]uint8{e0, e1, e2, e3, e4, e5, e6, e7, e8, e9, e10, e11, e12, e13, e14, e15}))
}

func Uint8x16Get(x Uint8x16, i uint8) uint8 { return (*[16]uint8)(unsafe.Pointer(&x))[i&15] }

func Uint8x16Splat(e uint8) Uint8x16 { return Uint8x16{}.SetElem(0, e).PermuteOrZero(Int8x16{}) }

func Uint8x16AsInt8x16(x Uint8x16) Int8x16 { return x.AsInt8x16() }

func Uint8x16AsInt16x8(x Uint8x16) Int16x8 { return x.AsInt16x8() }

func Uint8x16AsInt32x4(x Uint8x16) Int32x4 { return x.AsInt32x4() }

func Uint8x16AsInt64x2(x Uint8x16) Int64x2 { return x.AsInt64x2() }

func Uint8x16AsUint16x8(x Uint8x16) Uint16x8 { return x.AsUint16x8() }

func Uint8x16AsUint32x4(x Uint8x16) Uint32x4 { return x.AsUint32x4() }

func Uint8x16AsUint64x2(x Uint8x16) Uint64x2 { return x.AsUint64x2() }

func Uint8x16AsFloat32x4(x Uint8x16) Float32x4 { return x.AsFloat32x4() }

func Uint8x16AsFloat64x2(x Uint8x16) Float64x2 { return x.AsFloat64x2() }

func Uint8x16Add(x, y Uint8x16) Uint8x16 { return x.Add(y) }

func Uint8x16Sub(x, y Uint8x16) Uint8x16 { return x.Sub(y) }

func Uint8x16Mul(x, y Uint8x16) Uint8x16 {
	a, b := (*[16]uint8)(unsafe.Pointer(&x)), (*[16]uint8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] * b[i]
	}
	return x
}

func Uint8x16Div(x, y Uint8x16) Uint8x16 {
	a, b := (*[16]uint8)(unsafe.Pointer(&x)), (*[16]uint8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] / b[i]
	}
	return x
}

func Uint8x16Rem(x, y Uint8x16) Uint8x16 {
	a, b := (*[16]uint8)(unsafe.Pointer(&x)), (*[16]uint8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] % b[i]
	}
	return x
}

func Uint8x16And(x, y Uint8x16) Uint8x16 { return x.And(y) }

func Uint8x16Or(x, y Uint8x16) Uint8x16 { return x.Or(y) }

func Uint8x16Xor(x, y Uint8x16) Uint8x16 { return x.Xor(y) }

func Uint8x16Shl(x, y Uint8x16) Uint8x16 {
	a, b := (*[16]uint8)(unsafe.Pointer(&x)), (*[16]uint8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] << (uint64(b[i]) & 63)
	}
	return x
}

func Uint8x16Shr(x, y Uint8x16) Uint8x16 {
	a, b := (*[16]uint8)(unsafe.Pointer(&x)), (*[16]uint8)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] >> (uint64(b[i]) & 63)
	}
	return x
}

func Uint8x16Neg(x Uint8x16) Uint8x16 { return Uint8x16{}.Sub(x) }

func Uint8x16Not(x Uint8x16) Uint8x16 {
	return x.Xor(Uint8x16{}.AsInt32x4().Equal(Int32x4{}).ToInt32x4().AsUint8x16())
}

func Uint8x16Eq(x, y Uint8x16) Int8x16 { return x.AsInt8x16().Equal(y.AsInt8x16()).ToInt8x16() }

func Uint8x16Ne(x, y Uint8x16) Int8x16 {
	return Int8x16Not(x.AsInt8x16().Equal(y.AsInt8x16()).ToInt8x16())
}

func Uint8x16Lt(x, y Uint8x16) Int8x16 {
	f := Int8x16Splat(-1 << 7)
	return Int8x16Lt(x.AsInt8x16().Xor(f), y.AsInt8x16().Xor(f))
}

func Uint8x16Le(x, y Uint8x16) Int8x16 {
	f := Int8x16Splat(-1 << 7)
	return Int8x16Le(x.AsInt8x16().Xor(f), y.AsInt8x16().Xor(f))
}

func Uint8x16Gt(x, y Uint8x16) Int8x16 {
	f := Int8x16Splat(-1 << 7)
	return Int8x16Gt(x.AsInt8x16().Xor(f), y.AsInt8x16().Xor(f))
}

func Uint8x16Ge(x, y Uint8x16) Int8x16 {
	f := Int8x16Splat(-1 << 7)
	return Int8x16Ge(x.AsInt8x16().Xor(f), y.AsInt8x16().Xor(f))
}

func Uint16x8Zero() Uint16x8 { return Uint16x8{} }

func Uint16x8Set(e0, e1, e2, e3, e4, e5, e6, e7 uint16) Uint16x8 {
	return *(*Uint16x8)(unsafe.Pointer(&[8]uint16{e0, e1, e2, e3, e4, e5, e6, e7}))
}

func Uint16x8Get(x Uint16x8, i uint8) uint16 { return (*[8]uint16)(unsafe.Pointer(&x))[i&7] }

func Uint16x8Splat(e uint16) Uint16x8 {
	v := Uint16x8{}.SetElem(0, e).PermuteScalarsLo(0, 0, 0, 0).AsInt64x2()
	return v.InterleaveLo(v).AsUint16x8()
}

func Uint16x8AsInt8x16(x Uint16x8) Int8x16 { return x.AsInt8x16() }

func Uint16x8AsInt16x8(x Uint16x8) Int16x8 { return x.AsInt16x8() }

func Uint16x8AsInt32x4(x Uint16x8) Int32x4 { return x.AsInt32x4() }

func Uint16x8AsInt64x2(x Uint16x8) Int64x2 { return x.AsInt64x2() }

func Uint16x8AsUint8x16(x Uint16x8) Uint8x16 { return x.AsUint8x16() }

func Uint16x8AsUint32x4(x Uint16x8) Uint32x4 { return x.AsUint32x4() }

func Uint16x8AsUint64x2(x Uint16x8) Uint64x2 { return x.AsUint64x2() }

func Uint16x8AsFloat32x4(x Uint16x8) Float32x4 { return x.AsFloat32x4() }

func Uint16x8AsFloat64x2(x Uint16x8) Float64x2 { return x.AsFloat64x2() }

func Uint16x8Add(x, y Uint16x8) Uint16x8 { return x.Add(y) }

func Uint16x8Sub(x, y Uint16x8) Uint16x8 { return x.Sub(y) }

func Uint16x8Mul(x, y Uint16x8) Uint16x8 { return x.Mul(y) }

func Uint16x8Div(x, y Uint16x8) Uint16x8 {
	a, b := (*[8]uint16)(unsafe.Pointer(&x)), (*[8]uint16)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] / b[i]
	}
	return x
}

func Uint16x8Rem(x, y Uint16x8) Uint16x8 {
	a, b := (*[8]uint16)(unsafe.Pointer(&x)), (*[8]uint16)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] % b[i]
	}
	return x
}

func Uint16x8And(x, y Uint16x8) Uint16x8 { return x.And(y) }

func Uint16x8Or(x, y Uint16x8) Uint16x8 { return x.Or(y) }

func Uint16x8Xor(x, y Uint16x8) Uint16x8 { return x.Xor(y) }

func Uint16x8Shl(x, y Uint16x8) Uint16x8 {
	a, b := (*[8]uint16)(unsafe.Pointer(&x)), (*[8]uint16)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] << (uint64(b[i]) & 63)
	}
	return x
}

func Uint16x8Shr(x, y Uint16x8) Uint16x8 {
	a, b := (*[8]uint16)(unsafe.Pointer(&x)), (*[8]uint16)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] >> (uint64(b[i]) & 63)
	}
	return x
}

func Uint16x8Neg(x Uint16x8) Uint16x8 { return Uint16x8{}.Sub(x) }

func Uint16x8Not(x Uint16x8) Uint16x8 {
	return x.Xor(Uint16x8{}.AsInt32x4().Equal(Int32x4{}).ToInt32x4().AsUint16x8())
}

func Uint16x8Eq(x, y Uint16x8) Int16x8 { return x.AsInt16x8().Equal(y.AsInt16x8()).ToInt16x8() }

func Uint16x8Ne(x, y Uint16x8) Int16x8 {
	return Int16x8Not(x.AsInt16x8().Equal(y.AsInt16x8()).ToInt16x8())
}

func Uint16x8Lt(x, y Uint16x8) Int16x8 {
	f := Int16x8Splat(-1 << 15)
	return Int16x8Lt(x.AsInt16x8().Xor(f), y.AsInt16x8().Xor(f))
}

func Uint16x8Le(x, y Uint16x8) Int16x8 {
	f := Int16x8Splat(-1 << 15)
	return Int16x8Le(x.AsInt16x8().Xor(f), y.AsInt16x8().Xor(f))
}

func Uint16x8Gt(x, y Uint16x8) Int16x8 {
	f := Int16x8Splat(-1 << 15)
	return Int16x8Gt(x.AsInt16x8().Xor(f), y.AsInt16x8().Xor(f))
}

func Uint16x8Ge(x, y Uint16x8) Int16x8 {
	f := Int16x8Splat(-1 << 15)
	return Int16x8Ge(x.AsInt16x8().Xor(f), y.AsInt16x8().Xor(f))
}

func Uint32x4Zero() Uint32x4 { return Uint32x4{} }

func Uint32x4Set(e0, e1, e2, e3 uint32) Uint32x4 {
	return *(*Uint32x4)(unsafe.Pointer(&[4]uint32{e0, e1, e2, e3}))
}

func Uint32x4Get(x Uint32x4, i uint8) uint32 { return (*[4]uint32)(unsafe.Pointer(&x))[i&3] }

func Uint32x4Splat(e uint32) Uint32x4 {
	return Uint32x4{}.SetElem(0, e).AsInt32x4().PermuteScalars(0, 0, 0, 0).AsUint32x4()
}

func Uint32x4AsInt8x16(x Uint32x4) Int8x16 { return x.AsInt8x16() }

func Uint32x4AsInt16x8(x Uint32x4) Int16x8 { return x.AsInt16x8() }

func Uint32x4AsInt32x4(x Uint32x4) Int32x4 { return x.AsInt32x4() }

func Uint32x4AsInt64x2(x Uint32x4) Int64x2 { return x.AsInt64x2() }

func Uint32x4AsUint8x16(x Uint32x4) Uint8x16 { return x.AsUint8x16() }

func Uint32x4AsUint16x8(x Uint32x4) Uint16x8 { return x.AsUint16x8() }

func Uint32x4AsUint64x2(x Uint32x4) Uint64x2 { return x.AsUint64x2() }

func Uint32x4AsFloat32x4(x Uint32x4) Float32x4 { return x.AsFloat32x4() }

func Uint32x4AsFloat64x2(x Uint32x4) Float64x2 { return x.AsFloat64x2() }

func Uint32x4Add(x, y Uint32x4) Uint32x4 { return x.Add(y) }

func Uint32x4Sub(x, y Uint32x4) Uint32x4 { return x.Sub(y) }

func Uint32x4Mul(x, y Uint32x4) Uint32x4 { return x.Mul(y) }

func Uint32x4Div(x, y Uint32x4) Uint32x4 {
	a, b := (*[4]uint32)(unsafe.Pointer(&x)), (*[4]uint32)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] / b[i]
	}
	return x
}

func Uint32x4Rem(x, y Uint32x4) Uint32x4 {
	a, b := (*[4]uint32)(unsafe.Pointer(&x)), (*[4]uint32)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] % b[i]
	}
	return x
}

func Uint32x4And(x, y Uint32x4) Uint32x4 { return x.And(y) }

func Uint32x4Or(x, y Uint32x4) Uint32x4 { return x.Or(y) }

func Uint32x4Xor(x, y Uint32x4) Uint32x4 { return x.Xor(y) }

func Uint32x4Shl(x, y Uint32x4) Uint32x4 {
	a, b := (*[4]uint32)(unsafe.Pointer(&x)), (*[4]uint32)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] << (uint64(b[i]) & 63)
	}
	return x
}

func Uint32x4Shr(x, y Uint32x4) Uint32x4 {
	a, b := (*[4]uint32)(unsafe.Pointer(&x)), (*[4]uint32)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] >> (uint64(b[i]) & 63)
	}
	return x
}

func Uint32x4Neg(x Uint32x4) Uint32x4 { return Uint32x4{}.Sub(x) }

func Uint32x4Not(x Uint32x4) Uint32x4 {
	return x.Xor(Uint32x4{}.AsInt32x4().Equal(Int32x4{}).ToInt32x4().AsUint32x4())
}

func Uint32x4Eq(x, y Uint32x4) Int32x4 { return x.AsInt32x4().Equal(y.AsInt32x4()).ToInt32x4() }

func Uint32x4Ne(x, y Uint32x4) Int32x4 {
	return Int32x4Not(x.AsInt32x4().Equal(y.AsInt32x4()).ToInt32x4())
}

func Uint32x4Lt(x, y Uint32x4) Int32x4 {
	f := Int32x4Splat(-1 << 31)
	return Int32x4Lt(x.AsInt32x4().Xor(f), y.AsInt32x4().Xor(f))
}

func Uint32x4Le(x, y Uint32x4) Int32x4 {
	f := Int32x4Splat(-1 << 31)
	return Int32x4Le(x.AsInt32x4().Xor(f), y.AsInt32x4().Xor(f))
}

func Uint32x4Gt(x, y Uint32x4) Int32x4 {
	f := Int32x4Splat(-1 << 31)
	return Int32x4Gt(x.AsInt32x4().Xor(f), y.AsInt32x4().Xor(f))
}

func Uint32x4Ge(x, y Uint32x4) Int32x4 {
	f := Int32x4Splat(-1 << 31)
	return Int32x4Ge(x.AsInt32x4().Xor(f), y.AsInt32x4().Xor(f))
}

func Uint64x2Zero() Uint64x2 { return Uint64x2{} }

func Uint64x2Set(e0, e1 uint64) Uint64x2 { return *(*Uint64x2)(unsafe.Pointer(&[2]uint64{e0, e1})) }

func Uint64x2Get(x Uint64x2, i uint8) uint64 { return (*[2]uint64)(unsafe.Pointer(&x))[i&1] }

func Uint64x2Splat(e uint64) Uint64x2 {
	v := Uint64x2{}.SetElem(0, e).AsInt64x2()
	return v.InterleaveLo(v).AsUint64x2()
}

func Uint64x2AsInt8x16(x Uint64x2) Int8x16 { return x.AsInt8x16() }

func Uint64x2AsInt16x8(x Uint64x2) Int16x8 { return x.AsInt16x8() }

func Uint64x2AsInt32x4(x Uint64x2) Int32x4 { return x.AsInt32x4() }

func Uint64x2AsInt64x2(x Uint64x2) Int64x2 { return x.AsInt64x2() }

func Uint64x2AsUint8x16(x Uint64x2) Uint8x16 { return x.AsUint8x16() }

func Uint64x2AsUint16x8(x Uint64x2) Uint16x8 { return x.AsUint16x8() }

func Uint64x2AsUint32x4(x Uint64x2) Uint32x4 { return x.AsUint32x4() }

func Uint64x2AsFloat32x4(x Uint64x2) Float32x4 { return x.AsFloat32x4() }

func Uint64x2AsFloat64x2(x Uint64x2) Float64x2 { return x.AsFloat64x2() }

func Uint64x2Add(x, y Uint64x2) Uint64x2 { return x.Add(y) }

func Uint64x2Sub(x, y Uint64x2) Uint64x2 { return x.Sub(y) }

func Uint64x2Mul(x, y Uint64x2) Uint64x2 {
	a, b := (*[2]uint64)(unsafe.Pointer(&x)), (*[2]uint64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] * b[i]
	}
	return x
}

func Uint64x2Div(x, y Uint64x2) Uint64x2 {
	a, b := (*[2]uint64)(unsafe.Pointer(&x)), (*[2]uint64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] / b[i]
	}
	return x
}

func Uint64x2Rem(x, y Uint64x2) Uint64x2 {
	a, b := (*[2]uint64)(unsafe.Pointer(&x)), (*[2]uint64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] % b[i]
	}
	return x
}

func Uint64x2And(x, y Uint64x2) Uint64x2 { return x.And(y) }

func Uint64x2Or(x, y Uint64x2) Uint64x2 { return x.Or(y) }

func Uint64x2Xor(x, y Uint64x2) Uint64x2 { return x.Xor(y) }

func Uint64x2Shl(x, y Uint64x2) Uint64x2 {
	a, b := (*[2]uint64)(unsafe.Pointer(&x)), (*[2]uint64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] << (uint64(b[i]) & 63)
	}
	return x
}

func Uint64x2Shr(x, y Uint64x2) Uint64x2 {
	a, b := (*[2]uint64)(unsafe.Pointer(&x)), (*[2]uint64)(unsafe.Pointer(&y))
	for i := range a {
		a[i] = a[i] >> (uint64(b[i]) & 63)
	}
	return x
}

func Uint64x2Neg(x Uint64x2) Uint64x2 { return Uint64x2{}.Sub(x) }

func Uint64x2Not(x Uint64x2) Uint64x2 {
	return x.Xor(Uint64x2{}.AsInt32x4().Equal(Int32x4{}).ToInt32x4().AsUint64x2())
}

func Uint64x2Eq(x, y Uint64x2) Int64x2 { return x.AsInt64x2().Equal(y.AsInt64x2()).ToInt64x2() }

func Uint64x2Ne(x, y Uint64x2) Int64x2 {
	return Int64x2Not(x.AsInt64x2().Equal(y.AsInt64x2()).ToInt64x2())
}

func Uint64x2Lt(x, y Uint64x2) Int64x2 {
	f := Int64x2Splat(-1 << 63)
	return Int64x2Lt(x.AsInt64x2().Xor(f), y.AsInt64x2().Xor(f))
}

func Uint64x2Le(x, y Uint64x2) Int64x2 {
	f := Int64x2Splat(-1 << 63)
	return Int64x2Le(x.AsInt64x2().Xor(f), y.AsInt64x2().Xor(f))
}

func Uint64x2Gt(x, y Uint64x2) Int64x2 {
	f := Int64x2Splat(-1 << 63)
	return Int64x2Gt(x.AsInt64x2().Xor(f), y.AsInt64x2().Xor(f))
}

func Uint64x2Ge(x, y Uint64x2) Int64x2 {
	f := Int64x2Splat(-1 << 63)
	return Int64x2Ge(x.AsInt64x2().Xor(f), y.AsInt64x2().Xor(f))
}

func Float32x4Zero() Float32x4 { return Float32x4{} }

func Float32x4Set(e0, e1, e2, e3 float32) Float32x4 {
	return *(*Float32x4)(unsafe.Pointer(&[4]float32{e0, e1, e2, e3}))
}

func Float32x4Get(x Float32x4, i uint8) float32 { return (*[4]float32)(unsafe.Pointer(&x))[i&3] }

func Float32x4Splat(e float32) Float32x4 {
	return Float32x4{}.SetElem(0, e).AsInt32x4().PermuteScalars(0, 0, 0, 0).AsFloat32x4()
}

func Float32x4AsInt8x16(x Float32x4) Int8x16 { return x.AsInt8x16() }

func Float32x4AsInt16x8(x Float32x4) Int16x8 { return x.AsInt16x8() }

func Float32x4AsInt32x4(x Float32x4) Int32x4 { return x.AsInt32x4() }

func Float32x4AsInt64x2(x Float32x4) Int64x2 { return x.AsInt64x2() }

func Float32x4AsUint8x16(x Float32x4) Uint8x16 { return x.AsUint8x16() }

func Float32x4AsUint16x8(x Float32x4) Uint16x8 { return x.AsUint16x8() }

func Float32x4AsUint32x4(x Float32x4) Uint32x4 { return x.AsUint32x4() }

func Float32x4AsUint64x2(x Float32x4) Uint64x2 { return x.AsUint64x2() }

func Float32x4AsFloat64x2(x Float32x4) Float64x2 { return x.AsFloat64x2() }

func Float32x4Add(x, y Float32x4) Float32x4 { return x.Add(y) }

func Float32x4Sub(x, y Float32x4) Float32x4 { return x.Sub(y) }

func Float32x4Mul(x, y Float32x4) Float32x4 { return x.Mul(y) }

func Float32x4Div(x, y Float32x4) Float32x4 { return x.Div(y) }

func Float32x4Neg(x Float32x4) Float32x4 {
	return x.AsInt32x4().Xor(Int32x4Splat(-1 << 31)).AsFloat32x4()
}

func Float32x4Eq(x, y Float32x4) Int32x4 { return x.Equal(y).ToInt32x4() }

func Float32x4Ne(x, y Float32x4) Int32x4 { return x.NotEqual(y).ToInt32x4() }

func Float32x4Lt(x, y Float32x4) Int32x4 { return x.Less(y).ToInt32x4() }

func Float32x4Le(x, y Float32x4) Int32x4 { return x.LessEqual(y).ToInt32x4() }

func Float32x4Gt(x, y Float32x4) Int32x4 { return x.Greater(y).ToInt32x4() }

func Float32x4Ge(x, y Float32x4) Int32x4 { return x.GreaterEqual(y).ToInt32x4() }

func Float64x2Zero() Float64x2 { return Float64x2{} }

func Float64x2Set(e0, e1 float64) Float64x2 {
	return *(*Float64x2)(unsafe.Pointer(&[2]float64{e0, e1}))
}

func Float64x2Get(x Float64x2, i uint8) float64 { return (*[2]float64)(unsafe.Pointer(&x))[i&1] }

func Float64x2Splat(e float64) Float64x2 {
	v := Float64x2{}.SetElem(0, e).AsInt64x2()
	return v.InterleaveLo(v).AsFloat64x2()
}

func Float64x2AsInt8x16(x Float64x2) Int8x16 { return x.AsInt8x16() }

func Float64x2AsInt16x8(x Float64x2) Int16x8 { return x.AsInt16x8() }

func Float64x2AsInt32x4(x Float64x2) Int32x4 { return x.AsInt32x4() }

func Float64x2AsInt64x2(x Float64x2) Int64x2 { return x.AsInt64x2() }

func Float64x2AsUint8x16(x Float64x2) Uint8x16 { return x.AsUint8x16() }

func Float64x2AsUint16x8(x Float64x2) Uint16x8 { return x.AsUint16x8() }

func Float64x2AsUint32x4(x Float64x2) Uint32x4 { return x.AsUint32x4() }

func Float64x2AsUint64x2(x Float64x2) Uint64x2 { return x.AsUint64x2() }

func Float64x2AsFloat32x4(x Float64x2) Float32x4 { return x.AsFloat32x4() }

func Float64x2Add(x, y Float64x2) Float64x2 { return x.Add(y) }

func Float64x2Sub(x, y Float64x2) Float64x2 { return x.Sub(y) }

func Float64x2Mul(x, y Float64x2) Float64x2 { return x.Mul(y) }

func Float64x2Div(x, y Float64x2) Float64x2 { return x.Div(y) }

func Float64x2Neg(x Float64x2) Float64x2 {
	return x.AsInt64x2().Xor(Int64x2Splat(-1 << 63)).AsFloat64x2()
}

func Float64x2Eq(x, y Float64x2) Int64x2 { return x.Equal(y).ToInt64x2() }

func Float64x2Ne(x, y Float64x2) Int64x2 { return x.NotEqual(y).ToInt64x2() }

func Float64x2Lt(x, y Float64x2) Int64x2 { return x.Less(y).ToInt64x2() }

func Float64x2Le(x, y Float64x2) Int64x2 { return x.LessEqual(y).ToInt64x2() }

func Float64x2Gt(x, y Float64x2) Int64x2 { return x.Greater(y).ToInt64x2() }

func Float64x2Ge(x, y Float64x2) Int64x2 { return x.GreaterEqual(y).ToInt64x2() }
