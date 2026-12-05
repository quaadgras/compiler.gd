// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime_test

import (
	"runtime"
	"testing"
	"unsafe"
)

// The shadow of a large variable of a frame is written by
// runtime.cshadowfill81 and cshadowfill83 where its function is entered
// (cmd/compile's cshadowrange): it says where the variable begins and
// ends, from any word of it.

//go:noinline
func shadowVar(t *testing.T, name string, p unsafe.Pointer, size uintptr) {
	// (A last word that is only partly the variable's is in none for
	// the shadow.)
	for _, off := range []uintptr{0, 8, size / 2, size&^7 - 1} {
		base, n, ok := runtime.CShadowStackVar(unsafe.Add(p, off))
		if !ok || base != uintptr(p) || n != size {
			t.Errorf("%s: at %d of %d bytes at %#x: the shadow has %d bytes at %#x, %v", name, off, size, uintptr(p), n, base, ok)
		}
	}
}

//go:noinline
func shadowBytes(t *testing.T) {
	var a [4096]byte
	var b [300]byte
	var c [128]byte
	shadowVar(t, "[4096]byte", unsafe.Pointer(&a), unsafe.Sizeof(a))
	shadowVar(t, "[300]byte", unsafe.Pointer(&b), unsafe.Sizeof(b))
	shadowVar(t, "[128]byte", unsafe.Pointer(&c), unsafe.Sizeof(c))
}

//go:noinline
func shadowPointers(t *testing.T) {
	var a [512]*int
	var b struct {
		n [40]int
		p [40]*int
		m [3]int32
	}
	shadowVar(t, "[512]*int", unsafe.Pointer(&a), unsafe.Sizeof(a))
	shadowVar(t, "struct", unsafe.Pointer(&b), unsafe.Sizeof(b))
}

func TestCShadowFill(t *testing.T) {
	shadowBytes(t)
	shadowPointers(t)
}
