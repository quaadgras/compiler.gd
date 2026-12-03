// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package cxx is what cmd/cc's C++ library headers are made of that Go
// has already: a std::vector<T>'s elements are a []T, and so are a
// std::string's bytes and a std::deque's. The headers are C++, which
// constructs, copies and destroys the elements as C++ says; the memory
// they are in is Go's, with Go's type, made and grown here.
//
// A function of this package is called from the headers by the name
// __go_ and its own (cmd/cc's funcName), with the C++ type
// std::__go_slice<T> for a []T.
package cxx

import (
	"internal/abi"
	"internal/c23"
	"unsafe"
)

// A slice that holds elements has one more than its capacity says: the
// address of its end, which C++ makes an iterator of and compares with,
// is then in the array, and is the address of nothing else.

// SliceLen is len(*s).
func SliceLen[T any](s *[]T) c23.ULong { return c23.ULong(len(*s)) }

// SliceCap is the number of elements that *s has room for.
func SliceCap[T any](s *[]T) c23.ULong {
	if c := cap(*s); c > 0 {
		return c23.ULong(c - 1)
	}
	return 0
}

// SliceData is the address of the first element, nil if there is no
// array.
func SliceData[T any](s *[]T) *T { return unsafe.SliceData(*s) }

// SliceEnd is the address after the last element.
func SliceEnd[T any](s *[]T) *T {
	if v := *s; len(v) < cap(v) {
		// (What SliceRealloc made has an element after the last:
		// its address, which Go gives without a check of C's.)
		return &v[:len(v)+1][len(v)]
	}
	p := unsafe.SliceData(*s)
	if p == nil {
		return nil
	}
	return (*T)(unsafe.Add(unsafe.Pointer(p), uintptr(len(*s))*unsafe.Sizeof(*p)))
}

// SliceAt is &(*s)[i], which Go checks.
func SliceAt[T any](s *[]T, i c23.ULong) *T { return &(*s)[i] }

// SliceOf makes *s the n elements at p, which are in memory of C's or
// of Go's that the slice does not own: a view of an array that C++
// has, for code that indexes it many times. The elements are checked
// here, once, as a conversion of p to n of them is; an index is then
// Go's, checked against n and nothing else (SliceAt).
func SliceOf[T any](s *[]T, p *T, n c23.ULong) {
	if p == nil || n == 0 {
		*s = nil
		return
	}
	// (unsafe.Slice asks that the n elements are in one object; that
	// the object has them, each what T says, is asked here: an object
	// of C's is claimed for them, as a conversion claims it.)
	sliceOfCheck(unsafe.Pointer(p), abi.TypeFor[T](), uintptr(n))
	*s = unsafe.Slice(p, n)
}

//go:linkname sliceOfCheck runtime.c23Convert
func sliceOfCheck(p unsafe.Pointer, elem *abi.Type, n uintptr)

// SliceReset makes *s the slice of nothing: what a constructor starts
// with, in memory that held anything, and what a destructor leaves.
func SliceReset[T any](s *[]T) { *s = nil }

// SliceRealloc gives *s a new array with room for c elements, all zero,
// and its length again. It returns the old array's first element: the
// caller moves the elements over.
//
// Elements without pointers are in C's memory, whose checks the compiled
// code makes itself: a pointer to one is nearly always one that C++ has
// stepped through the array.
//
//go:nocheckptr
func SliceRealloc[T any](s *[]T, c c23.ULong) *T {
	old := unsafe.SliceData(*s)
	n := len(*s)
	if uint64(c) < uint64(n) {
		c = c23.ULong(n)
	}
	if p := c23.AllocNumbers[T](uint64(c) + 1); p != nil {
		*s = unsafe.Slice(p, int(c)+1)[:n]
		return old
	}
	*s = make([]T, n, int(c)+1)
	return old
}

// SliceMove copies the n elements at from to to, in the array that *s
// has: what C++ does not need to be asked how to move.
func SliceMove[T any](s *[]T, to, from, n c23.ULong) {
	copy((*s)[to:to+n], (*s)[from:from+n])
}

// SliceCopy copies the n elements at p to the beginning of *s, which has
// room for them.
func SliceCopy[T any](s *[]T, p *T, n c23.ULong) {
	if n != 0 {
		copy((*s)[:n:cap(*s)], unsafe.Slice(p, n))
	}
}

// SliceSetLen makes the length n, which the array has room for. The
// elements that it drops are zeroed (the caller destroyed them): the
// collector does not see what they pointed to; those that it adds are
// zero, for the caller to construct.
func SliceSetLen[T any](s *[]T, n c23.ULong) {
	if uint64(n) >= uint64(cap(*s)) && n != 0 {
		panic("cxx: a length that the array has no room for")
	}
	old := len(*s)
	if int(n) < old {
		clear((*s)[n:old])
	}
	*s = (*s)[:n]
}

// SliceSwap exchanges two slices.
func SliceSwap[T any](a, b *[]T) { *a, *b = *b, *a }

// SliceTake moves src's array to dst, whose own is dropped, and leaves
// src with none.
func SliceTake[T any](dst, src *[]T) {
	if dst != src {
		*dst, *src = *src, nil
	}
}
