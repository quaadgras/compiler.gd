// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !(linux && amd64)

package runtime

// cNativeExtent: there is no native code but the program's here.
func cNativeExtent(a uintptr) (after uintptr, ok bool) { return 0, false }

// cNativeStackBounds: there are no native stacks here.
func cNativeStackBounds(mp *m, sp uintptr) (lo, hi uintptr, ok bool) { return 0, 0, false }

func cNativeMExit(mp *m) {}

func cNativeStub(v uintptr) bool { return false }

// cHWCap2, cMInit: FS is not changed for native code here (cnative.go).
func cHWCap2(val uintptr) {}

func cMInit() {}
