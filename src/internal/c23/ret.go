// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"reflect"
	"strings"
	"unsafe"
)

// R1 to R8 are the words of a small struct without pointers, which is
// what a call through a pointer to a function that returns one gives
// (cmd/cc's retWords).
type (
	R1 struct{ A uint64 }
	R2 struct{ A, B uint64 }
	R3 struct{ A, B, C uint64 }
	R4 struct{ A, B, C, D uint64 }
	R5 struct{ A, B, C, D, E uint64 }
	R6 struct{ A, B, C, D, E, F uint64 }
	R7 struct{ A, B, C, D, E, F, G uint64 }
	R8 struct{ A, B, C, D, E, F, G, H uint64 }
)

// RPtr is the struct that the words are of, or the member of a union in
// its bytes: a T without pointers, no larger than R.
//
//go:nocheckptr
func RPtr[T, R any](r *R) *T { return (*T)(unsafe.Pointer(r)) }

// resultWords is how many words the result of a function of type ft is,
// if that is one of R1 to R8, and 0 otherwise.
func resultWords(ft reflect.Type) int {
	if ft.NumOut() != 1 {
		return 0
	}
	t := ft.Out(0)
	if t.PkgPath() != "internal/c23" || len(t.Name()) != 2 || !strings.HasPrefix(t.Name(), "R") || t.Kind() != reflect.Struct {
		return 0
	}
	return t.NumField()
}

// throughAddress is the type of a function like ft's that stores its
// result, one of R1 to R8, where its first argument says.
func throughAddress(ft reflect.Type) reflect.Type {
	in := []reflect.Type{reflect.TypeFor[*Void]()}
	for i := range ft.NumIn() {
		in = append(in, ft.In(i))
	}
	return reflect.FuncOf(in, nil, ft.IsVariadic())
}

// resultAs is f, a function that takes the address of its result first,
// as one of type ft that returns its words.
func resultAs(f reflect.Value, ft reflect.Type) any {
	return reflect.MakeFunc(ft, func(in []reflect.Value) []reflect.Value {
		r := reflect.New(ft.Out(0))
		f.Call(append([]reflect.Value{reflect.ValueOf((*Void)(r.UnsafePointer()))}, in...))
		return []reflect.Value{r.Elem()}
	}).Interface()
}
