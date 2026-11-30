// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && (amd64 || arm64)

package runtime

import (
	"internal/goarch"
	"internal/runtime/atomic"
	"internal/runtime/syscall/linux"
	"unsafe"
)

const (
	zdataStack = 16 << 10

	zdataSysFutex            = 202*goarch.IsAmd64 + 98*goarch.IsArm64
	zdataSysSchedGetaffinity = 204*goarch.IsAmd64 + 123*goarch.IsArm64
	zdataSysMunmap           = 11*goarch.IsAmd64 + 215*goarch.IsArm64
	zdataSysExitGroup        = 231*goarch.IsAmd64 + 94*goarch.IsArm64
)

type zdataOS struct {
	stack [zdataThreads][zdataStack]byte
	tid   [zdataThreads]uint32
	cpus  [1024]byte // a set
}

// The segment is at the first multiple of the largest page, 64 kB.
//
//go:nosplit
func zdataFind(end, text uintptr) uintptr {
	return (end + 64<<10 - 1) &^ (64<<10 - 1)
}

//go:nosplit
func zdataNCPU() uintptr {
	o := &zdataMem.os
	n := uintptr(0)
	r, _, e := linux.Syscall6(zdataSysSchedGetaffinity, 0, unsafe.Sizeof(o.cpus), uintptr(unsafe.Pointer(&o.cpus)), 0, 0, 0)
	if e == 0 && r <= unsafe.Sizeof(o.cpus) {
		for i := uintptr(0); i < r; i++ {
			for b := o.cpus[i&1023]; b != 0; b &= b - 1 {
				n++
			}
		}
	}
	return n
}

//go:nosplit
func zdataSpawn(i uintptr) {
	o := &zdataMem.os
	i &= zdataThreads - 1
	// The top of the stack is room for the spills of zdataWork's argument.
	top := uintptr(unsafe.Pointer(&o.stack[i])) + zdataStack - 64
	zdataClone(top&^15, uintptr(unsafe.Pointer(&o.tid[i])), i)
}

// zdataClone starts a thread that calls zdataWork(i) on the stack that
// ends at top and ends, for the kernel to zero *tid then. Without it,
// the others do its work. (rt0_linux_*.s)
func zdataClone(top, tid, i uintptr) int

//go:nosplit
func zdataJoin(i uintptr) {
	// The kernel zeroes it when the thread ends.
	t := &zdataMem.os.tid[i&(zdataThreads-1)]
	for {
		v := atomic.Load(t)
		if v == 0 {
			return
		}
		linux.Syscall6(zdataSysFutex, uintptr(unsafe.Pointer(t)), 0, uintptr(v), 0, 0, 0)
	}
}

//go:nosplit
func zdataReadOnly(addr, n uintptr) bool {
	_, _, e := linux.Syscall6(linux.SYS_MPROTECT, addr, n, _PROT_READ, 0, 0, 0)
	return e == 0
}

//go:nosplit
func zdataDone(base, n uintptr) {
	linux.Syscall6(zdataSysMunmap, base, n, 0, 0, 0, 0)
}

// zdataFail ends a program whose data is damaged.
//
//go:nosplit
func zdataFail() {
	for {
		linux.Syscall6(zdataSysExitGroup, 2, 0, 0, 0, 0, 0)
	}
}
