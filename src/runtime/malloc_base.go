// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !godot || thasm

package runtime

import (
	"internal/goarch"
	"internal/goos"
)

const (
	// godotNative is 1 for a GOOS=godot program of a machine's own
	// instructions (mem_godot_native.go).
	godotNative = 0

	// heapSmall is 1 where the heap has 40 bits of addresses and
	// arenas of 4 MiB (see heapAddrBits).
	heapSmall = goos.IsIos * goarch.IsArm64

	arenaBaseOffset = arenaBaseOffsetConst
	// A typed version of this constant that will make it into DWARF (for viewcore).
	arenaBaseOffsetUintptr = uintptr(arenaBaseOffset)
)
