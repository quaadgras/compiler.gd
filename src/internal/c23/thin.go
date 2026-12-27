// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"internal/abi"
	"math/bits"
	"unsafe"
)

// What cmd/cc's translation (doc/gd/cc.md) uses, which is 1:1: there a C
// pointer is Go's, *T or unsafe.Pointer, a C object is a Go variable of
// the type that mirrors it, and the checks are the ones the compiler
// makes of unsafe.Pointer (doc/gd/unsafe.md), not this package's. The
// library is still this package's, which takes a *Void: Thin makes one of
// a Go pointer where the library is called.

// Lit is the array A whose bytes are s: a string literal's object.
func Lit[A any](s string) (a A) {
	copy(slice(unsafe.Pointer(&a), unsafe.Sizeof(a)), s)
	return a
}

// What malloc gives is an object of the runtime's spans of C's objects
// (runtime/cspan.go). It is n bytes to every check of a pointer, with a
// byte after it that the pointer to its end points to. For each of its
// words the runtime knows whether it holds a pointer or none, from what
// C stores there, and the collector looks at a word that may hold one
// as it looks at a word that it has no type for.

// AllocOf is malloc(n) converted to *T: its words begin as those of an
// array of T's, pointers where T has them. (The conversion is of what
// was allocated for it, and needs no check.)
//
//go:nocheckptr
func AllocOf[T any](n uint64) *T {
	if n != uint64(uintptr(n)) {
		return nil
	}
	var z T
	if uintptr(n) < unsafe.Sizeof(z) {
		return (*T)(allocShort(uintptr(n), abi.TypeFor[T]()))
	}
	return (*T)(malloc(uintptr(n), unsafe.Pointer(abi.TypeFor[T]()), false))
}

// allocShort is malloc(n) for a pointer to t, which is larger than n
// bytes: a pointer to the end of its object, which nothing is loaded or
// stored through, as the conversion of a pointer to so few bytes is
// (runtime.checkptrConvC). A T that is not all there has no member that
// is: the members are reached with no check. Not for a struct that may
// be allocated without all of the array it ends with, if what is before
// the array fits (the runtime's cShortOK).
//
//go:nocheckptr
//go:noinline
func allocShort(n uintptr, t *abi.Type) unsafe.Pointer {
	p := malloc(n, unsafe.Pointer(t), false)
	if p == nil || endTag == 0 {
		return p
	}
	if st := t.StructType(); st != nil && len(st.Fields) > 0 {
		f := &st.Fields[len(st.Fields)-1]
		if f.Typ.Kind() == abi.Array && f.Typ.Size_ >= 64<<10 && f.Offset <= n {
			return p
		}
	}
	return unsafe.Add(p, endTag)
}

// AllocRaw is malloc(n) that is given no type: any word of it may hold
// a pointer, until C stores something else there. NULL if there is no
// object of n bytes.
func AllocRaw(n uint64) *Void {
	if n != uint64(uintptr(n)) {
		return nil
	}
	return (*Void)(malloc(uintptr(n), nil, false))
}

// MulSize returns a times b, the size in bytes of calloc's a objects of
// b: or, if that is more than a size holds, a size that nothing is
// allocated for.
func MulSize(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	if hi != 0 {
		return ^uint64(0)
	}
	return lo
}

// malloc allocates n bytes, zeroed: for values of typ, a *abi.Type, if
// it is not nil, and for no pointers if scalar is set.
//
//go:linkname malloc runtime.c23Malloc
func malloc(n uintptr, typ unsafe.Pointer, scalar bool) unsafe.Pointer

// memmove copies n bytes, the words of them that may be pointers as
// pointers are copied.
//
//go:linkname memmove runtime.c23Memmove
//go:noescape
func memmove(to, from unsafe.Pointer, n uintptr)

//go:linkname memset runtime.c23Memset
//go:noescape
func memset(to unsafe.Pointer, c byte, n uintptr)

// usable returns the number of bytes from p to the end of the object of
// C's that it points into, and whether it points into one.
//
//go:linkname usable runtime.c23Usable
//go:noescape
func usable(p unsafe.Pointer) (uintptr, bool)

// sizeOf is the number of bytes from p to the end of the heap object it
// points into: 0 if it points to none.
func sizeOf(p unsafe.Pointer) uintptr {
	base, size := object(p)
	if base == nil {
		return 0
	}
	return size - (uintptr(p) - uintptr(base))
}

// arrayOf reports whether the n bytes at p may be an array of t's.
//
//go:linkname arrayOf runtime.c23ArrayOf
//go:noescape
func arrayOf(p unsafe.Pointer, t *abi.Type, n uintptr) bool

// ReallocOf1 is realloc(p, n) converted to *T: an array of T's, unless
// what is copied is not one. (An allocator that keeps each block's size
// before it, in a long long, moves it as a pointer to that: the block's
// pointers are none if its words are claimed for numbers.)
func ReallocOf1[T any](p *T, n uint64) *T {
	if p != nil && !arrayOf(unsafe.Pointer(p), abi.TypeFor[T](), uintptr(n)) {
		return (*T)(unsafe.Pointer(ReallocRaw((*Void)(unsafe.Pointer(p)), n)))
	}
	q := AllocOf[T](n)
	if p != nil && q != nil {
		memmove(unsafe.Pointer(q), unsafe.Pointer(p), min(uintptr(n), reallocSize(unsafe.Pointer(p))))
	}
	return q
}

// ReallocRaw is realloc(p, n) that is given no type.
func ReallocRaw(p *Void, n uint64) *Void {
	q := AllocRaw(n)
	if p != nil && q != nil {
		memmove(unsafe.Pointer(q), unsafe.Pointer(p), min(uintptr(n), reallocSize(unsafe.Pointer(p))))
	}
	return q
}

// reallocSize is the number of bytes that realloc copies from p: what
// its object has from p on. C says that p is what malloc returned; a
// pointer into an object of the heap is taken for what is left of the
// object (aligned_alloc's is one), and a pointer to anything else, the
// stack or the program's data, is not something to copy from.
func reallocSize(p unsafe.Pointer) uintptr {
	if base, _ := object(p); base == nil {
		RaiseFault("realloc of what malloc did not return", uintptr(p))
	}
	_, after, ok := extent(p)
	if !ok {
		RaiseFault("realloc of what malloc did not return", uintptr(p))
	}
	return after
}

// Free1 is free: the collector frees.
func Free1(p *Void) {}

// MallocAligned is aligned_alloc: n bytes at a multiple of align. They
// are the last of an object that is as much longer as it takes to have
// such an address in it: what is after them is not the object's.
func MallocAligned(align, n uintptr) *Void {
	if n+align < n {
		return nil
	}
	p := AllocRaw(uint64(n + align))
	if p == nil {
		return nil
	}
	pad := (align - Addr(p)%align) % align
	return Add((*Void)(trim(unsafe.Pointer(p), pad+n)), int(pad))
}

// trim makes the object at p, which malloc just returned, one of n
// bytes, and returns the pointer to it.
//
//go:linkname trim runtime.c23Trim
func trim(p unsafe.Pointer, n uintptr) unsafe.Pointer

// NewAligned allocates an object of type T at a multiple of align.
func NewAligned[T any](align uintptr) *Void { return NewAlignedT(TinfoOf[T](), align) }

// NewAlignedT allocates an object of type t at a multiple of align.
func NewAlignedT(t *Type, align uintptr) *Void { return NewArrayAlignedT(t, t.size, align) }

// NewArrayAlignedT allocates n bytes as an array of t's at a multiple
// of align: in memory that has no type, since Go aligns no type so.
func NewArrayAlignedT(t *Type, n, align uintptr) *Void { return MallocAligned(align, max(n, 1)) }

// The library's functions that 1:1 code calls most, on Go's pointers.

// Strlen1 is strlen: of a string that ends in what s points into.
func Strlen1(s *Void) uint64 { return uint64(len(StringAt(s))) }

// Strcmp1 is strcmp. Each string is read as far as its object goes, and
// no further: strings that do not differ and do not end there are a
// fault.
func Strcmp1(a, b *Void) int32 {
	x, y := BytesFrom(a), BytesFrom(b)
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			return int32(x[i]) - int32(y[i])
		}
		if x[i] == 0 {
			return 0
		}
	}
	RaiseFault("strcmp of strings with no end in their objects", Addr(a))
	return 0
}

// Memcpy1 is memcpy and memmove: the n bytes are in the object that
// each pointer points into, which the runtime's copy sees to
// (runtime.c23Memmove).
func Memcpy1(to, from *Void, n uint64) *Void {
	if n != 0 {
		if n != uint64(uintptr(n)) {
			outside(to, ^uintptr(0), 0, true)
		}
		memmove(unsafe.Pointer(to), unsafe.Pointer(from), uintptr(n))
	}
	return to
}

// Memset1 is memset: the n bytes are in the object that to points into.
func Memset1(to *Void, c int32, n uint64) *Void {
	if n != 0 {
		if n != uint64(uintptr(n)) {
			outside(to, ^uintptr(0), 0, true)
		}
		memset(unsafe.Pointer(to), byte(c), uintptr(n))
	}
	return to
}

// SizeOf1 is the number of bytes from p to the end of the object it
// points into (malloc_usable_size): what was asked for, if malloc gave
// it with no type, and otherwise what the collector knows, the object's
// size class, less the byte that stays after every object (see AllocOf).
func SizeOf1(p *Void) uint64 {
	if n, ok := usable(unsafe.Pointer(p)); ok {
		return uint64(n)
	}
	return uint64(max(sizeOf(unsafe.Pointer(p)), 1) - 1)
}

// labels are what the addresses of labels (GNU's &&label) point to: one
// byte for each label of a function, by its number.
var labels [1 << 16]byte

// LabelAddr is the address of the label numbered id.
func LabelAddr(id int) *Void { return (*Void)(unsafe.Pointer(&labels[id])) }

// LabelOf is the number of the label whose address is p: -1 if p is not
// one's.
func LabelOf(p *Void) int {
	d := Addr(p) - Addr((*Void)(unsafe.Pointer(&labels[0])))
	if d >= uintptr(len(labels)) {
		return -1
	}
	return int(d)
}

//go:linkname allowIntegers runtime.c23AllowIntegers
func allowIntegers()

func init() { allowIntegers() }

// Slot16 is a variable of a function that has room for a T without
// pointers at an address that is a multiple of 16, which Ptr returns.
// (The stack is aligned to 8, and one that is copied is copied to
// addresses that differ by a multiple of 16.)
type Slot16[T any] struct {
	_ [0]uint64
	v T
	_ uint64
}

//go:nocheckptr
func (s *Slot16[T]) Ptr() *T {
	return (*T)(unsafe.Add(unsafe.Pointer(s), -uintptr(unsafe.Pointer(s))&8))
}

// A16 is a T that is aligned to 16 bytes, as Go aligns a slice of the
// data or the heap.
type A16[T any] struct {
	_ [0][]byte
	V T
}

// At is the address of element i of the array a: of C's a + i, which may
// be past a's end, and is checked as any arithmetic then.
func At[T any](a []T, i int) *T {
	if uint(i) < uint(len(a)) {
		return &a[i]
	}
	return atOut(a, i)
}

//go:noinline
func atOut[T any](a []T, i int) *T {
	// (It claims nothing: what follows the array is something else.)
	return ConvSoft[T](unsafe.Add(unsafe.Pointer(unsafe.SliceData(a)), i*int(unsafe.Sizeof(*new(T)))))
}

// Adjust is the address of the base class that a member function is of,
// n bytes after p: nearly always p itself.
func Adjust[T any](p *T, n int) *T {
	if n == 0 {
		return p
	}
	return adjustBy(p, n)
}

//go:noinline
func adjustBy[T any](p *T, n int) *T {
	return (*T)(unsafe.Add(ByteView(unsafe.Pointer(p)), n))
}

// AdjustVoid is Adjust for a class that is not known.
func AdjustVoid(p *Void, n int) *Void {
	if n == 0 {
		return p
	}
	return adjustVoid(p, n)
}

//go:noinline
func adjustVoid(p *Void, n int) *Void {
	return (*Void)(unsafe.Add(ByteView(unsafe.Pointer(p)), n))
}

// AllocNumbers allocates n values of T in C's memory, zeroed, if T has no
// pointers: claimed for none, but for bytes, which are memory for
// anything. It returns nil if T has some, or no size.
//
//go:nocheckptr
func AllocNumbers[T any](n uint64) *T {
	t := abi.TypeFor[T]()
	if t.Pointers() || t.Size_ == 0 || n > uint64(1<<47)/uint64(t.Size_) {
		return nil
	}
	return (*T)(malloc(uintptr(n)*t.Size_, nil, t.Align_ != 1))
}
