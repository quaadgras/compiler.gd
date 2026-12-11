// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package sysrand

import "unsafe"

// hostRandom is the engine's random (runtime/os_godot.go), pushed via linkname.
//
//go:linkname hostRandom
//go:noescape
func hostRandom(p unsafe.Pointer, n uintptr)

func read(b []byte) error {
	if len(b) > 0 {
		hostRandom(unsafe.Pointer(&b[0]), uintptr(len(b)))
	}
	return nil
}
