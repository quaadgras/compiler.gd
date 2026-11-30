// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"internal/abi"
	"internal/goarch"
	"unsafe"
)

type zdataOS struct {
	thread [zdataThreads]uintptr
	mib    [2]uint32
	ncpu   uint32
	len    uintptr
}

// The segment is at the first page. (No more can be rounded to: the
// program may be at any page.)
//
//go:nosplit
func zdataFind(end, text uintptr) uintptr {
	const page = 4<<10*goarch.IsAmd64 + 16<<10*goarch.IsArm64
	return (end + page - 1) &^ (page - 1)
}

//go:nosplit
func zdataNCPU() uintptr {
	o := &zdataMem.os
	o.mib[0] = _CTL_HW
	o.mib[1] = _HW_NCPU
	o.len = 4
	zdataCall(abi.FuncPCABI0(zdata_sysctl), uintptr(unsafe.Pointer(&o.mib)), 2,
		uintptr(unsafe.Pointer(&o.ncpu)), uintptr(unsafe.Pointer(&o.len)), 0, 0)
	return uintptr(o.ncpu)
}

//go:nosplit
func zdataSpawn(i uintptr) {
	t := &zdataMem.os.thread[i&(zdataThreads-1)]
	if int32(zdataCall(abi.FuncPCABI0(zdata_pthread_create), uintptr(unsafe.Pointer(t)), 0,
		abi.FuncPCABI0(zdataThread), i, 0, 0)) != 0 {
		*t = 0
	}
}

// zdataThread is what the threads run: it calls zdataWork.
func zdataThread()

// zdataCall calls a function with C's calling convention. It is usable
// without a g.
func zdataCall(fn, a1, a2, a3, a4, a5, a6 uintptr) uintptr

// Jumps to functions of libSystem's.
func zdata_sysctl()
func zdata_pthread_create()
func zdata_pthread_join()
func zdata_mprotect()
func zdata_exit()

//go:nosplit
func zdataJoin(i uintptr) {
	t := zdataMem.os.thread[i&(zdataThreads-1)]
	if t == 0 {
		return // it could not be made, and the others did its work
	}
	zdataCall(abi.FuncPCABI0(zdata_pthread_join), t, 0, 0, 0, 0, 0)
}

//go:nosplit
func zdataReadOnly(addr, n uintptr) bool {
	return int32(zdataCall(abi.FuncPCABI0(zdata_mprotect), addr, n, _PROT_READ, 0, 0, 0)) == 0
}

//go:nosplit
func zdataDone(base, n uintptr) {}

// zdataFail ends a program whose data is damaged.
//
//go:nosplit
func zdataFail() {
	for {
		zdataCall(abi.FuncPCABI0(zdata_exit), 2, 0, 0, 0, 0, 0)
	}
}

//go:cgo_import_dynamic libc_pthread_join pthread_join "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_mprotect mprotect "/usr/lib/libSystem.B.dylib"
