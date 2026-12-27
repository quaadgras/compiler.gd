// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !wasm.split

package c23

import (
	"internal/abi"
	"sync/atomic"
	"unsafe"
)

// seal returns the pointer that C is given to an object of the
// library's (a Handle, a Func, a VaList), and unseal the pointer to the
// object of type t that such a pointer is to, or nil. They are the
// pointer itself here: what keeps C out of the object is that it holds
// an interface and nothing else, which the compiler's checks and the
// runtime's refuse C (see Handle).
func seal(p unsafe.Pointer) *Void { return (*Void)(p) }

func unseal(s *seen, p *Void, t *abi.Type) unsafe.Pointer {
	if !s.is(unsafe.Pointer(p), t) {
		return nil
	}
	return unsafe.Pointer(p)
}

// funcSeen returns the Func that p points to if it is one that was found
// to be one before and is still in funcs, and nil otherwise. An address
// there is of nothing else for as long as it is there, since funcs keeps
// the object, and what a call loads of it (its functions, and their
// types) was stored before C had the pointer and does not change.
//
//go:nocheckptr
func funcSeen(p *Void) *Func {
	if p != nil && atomic.LoadPointer(&funcs[uintptr(unsafe.Pointer(p))>>4%uintptr(len(funcs))]) == unsafe.Pointer(p) {
		return (*Func)(unsafe.Pointer(p))
	}
	return nil
}
