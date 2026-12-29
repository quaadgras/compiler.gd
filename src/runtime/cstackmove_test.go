// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime_test

import (
	"runtime"
	"testing"
	"unsafe"
)

type cMoved struct {
	next *cMoved
	name unsafe.Pointer
	n    uintptr
	v    *int32
	last *cMoved
}

// cStackDepths runs f at every depth of a new goroutine's stack at which
// what f calls may be what grows it.
func cStackDepths(f func()) {
	done := make(chan bool)
	for depth := range 700 {
		for pad := range 2 {
			go func() {
				if pad == 0 {
					cStackDeep(depth, f)
				} else {
					cStackDeeper(depth, f)
				}
				done <- true
			}()
			<-done
		}
	}
}

//go:noinline
func cStackDeep(n int, f func()) {
	if n == 0 {
		f()
		return
	}
	cStackDeep(n-1, f)
}

//go:noinline
func cStackDeeper(n int, f func()) {
	var pad [3]uintptr
	cStackUsed(unsafe.Pointer(&pad))
	cStackDeep(n, f)
}

//go:noinline
func cStackUsed(p unsafe.Pointer) {}

// TestCStackMoves has the checks of C's code look at a variable of the
// stack at the moment that the stack is copied: they look it up by its
// address, which is another then.
func TestCStackMoves(t *testing.T) {
	from := (*cMoved)(runtime.CConvert(runtime.MallocC(unsafe.Sizeof(cMoved{})), cMoved{}, 1))
	v := (*int32)(runtime.CConvert(runtime.MallocC(4), int32(0), 1))
	name := runtime.MallocC(8)
	from.next, from.name, from.n, from.v, from.last = from, name, 5, v, from
	// Integers, which are no pointers where they are copied to.
	ints := (*[5]uintptr)(runtime.CConvert(runtime.MallocC(40), [5]uintptr{}, 1))
	for i := range ints {
		ints[i] = uintptr(unsafe.Pointer(from))
	}

	bad := func(what string, n *int) {
		if *n != 0 {
			t.Errorf("%s: wrong at %d depths of the stack", what, *n)
		}
	}
	var copied, back, forged, bytes, stored, past int
	cStackDepths(func() {
		var to cMoved
		runtime.CMemmove(unsafe.Pointer(&to), unsafe.Pointer(from), unsafe.Sizeof(to))
		if to != *from {
			copied++
		}
	})
	bad("a copy to a variable", &copied)
	cStackDepths(func() {
		to := *from
		runtime.CMemmove(unsafe.Pointer(from), unsafe.Pointer(&to), unsafe.Sizeof(to))
		if *from != to || to.v != v {
			back++
		}
	})
	bad("a copy from a variable", &back)
	cStackDepths(func() {
		var to cMoved
		runtime.CMemmove(unsafe.Pointer(&to), unsafe.Pointer(ints), unsafe.Sizeof(to))
		if uintptr(unsafe.Pointer(to.next)) == ints[0] || uintptr(to.name) == ints[1] || to.n != ints[2] ||
			uintptr(unsafe.Pointer(to.v)) == ints[3] || uintptr(unsafe.Pointer(to.last)) == ints[4] {
			forged++
		}
	})
	bad("integers copied to a variable's pointers", &forged)
	cStackDepths(func() {
		to := *from
		if !runtime.CByteOver(unsafe.Pointer(&to), 8) || runtime.CByteOver(unsafe.Pointer(&to.n), 8) {
			bytes++
		}
	})
	bad("bytes over a variable's pointer", &bytes)
	cStackDepths(func() {
		to := *from
		// (A pointer to an int32 is none to a cMoved.)
		if runtime.CPtrStore(unsafe.Pointer(&to.next), unsafe.Pointer(v)) == unsafe.Pointer(v) ||
			runtime.CPtrStore(unsafe.Pointer(&to.v), unsafe.Pointer(v)) != unsafe.Pointer(v) {
			stored++
		}
	})
	bad("a pointer stored in a variable", &stored)
	cStackDepths(func() {
		to := *from
		if _, n, _ := runtime.CExtent(unsafe.Pointer(&to.n)); n != 24 {
			past++
		}
	})
	bad("where a variable ends", &past)
}
