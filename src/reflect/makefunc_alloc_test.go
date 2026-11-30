// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package reflect_test

import (
	"reflect"
	"runtime"
	"testing"
)

// A call of a function that MakeFunc made allocates a Value for each of
// its parameters: not one for each number that fits in the type's count
// of them, whose top bit says that the compiler added parameters (a
// function that returns a pointer has one).
func TestMakeFuncCallAlloc(t *testing.T) {
	x := new(int)
	f := reflect.MakeFunc(reflect.TypeFor[func(string) *int](), func(in []reflect.Value) []reflect.Value {
		return []reflect.Value{reflect.ValueOf(x)}
	}).Interface().(func(string) *int)
	const calls = 100
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 0; i < calls; i++ {
		if f("a") != x {
			t.Fatal("wrong result")
		}
	}
	runtime.ReadMemStats(&after)
	if per := (after.TotalAlloc - before.TotalAlloc) / calls; per > 4096 {
		t.Errorf("a call allocates %d bytes", per)
	}
}
