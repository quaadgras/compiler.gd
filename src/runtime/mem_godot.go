// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package runtime

import "unsafe"

// Don't split the stack as this function may be invoked without a valid G,
// which prevents us from allocating more stack.
//
//go:nosplit
func sysAllocOS(n uintptr, _ string) unsafe.Pointer {
	return hostMap(nil, n, 3)
}

func sysUnusedOS(v unsafe.Pointer, n uintptr) {
	hostDiscard(v, n)
}

func sysUsedOS(v unsafe.Pointer, n uintptr) {}

func sysHugePageOS(v unsafe.Pointer, n uintptr) {}

func sysNoHugePageOS(v unsafe.Pointer, n uintptr) {}

func sysHugePageCollapseOS(v unsafe.Pointer, n uintptr) {}

// Don't split the stack as this function may be invoked without a valid G,
// which prevents us from allocating more stack.
//
//go:nosplit
func sysFreeOS(v unsafe.Pointer, n uintptr) {
	hostUnmap(v, n)
}

func sysFaultOS(v unsafe.Pointer, n uintptr) {
	hostProtect(v, n, 0)
}

func sysReserveOS(v unsafe.Pointer, n uintptr, _ string) unsafe.Pointer {
	return hostMap(v, n, 0)
}

func sysMapOS(v unsafe.Pointer, n uintptr, _ string) {
	if hostProtect(v, n, 3) != 0 {
		throw("runtime: out of memory")
	}
}

func needZeroAfterSysUnusedOS() bool {
	return true
}
