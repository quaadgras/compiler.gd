// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build amd64

package runtime

import (
	"internal/abi"
	"unsafe"
)

//go:cgo_import_dynamic runtime._VirtualProtect VirtualProtect%4 "kernel32.dll"

var _VirtualProtect stdFunction

type zdataOS struct {
	handle [zdataThreads]uintptr
	mask   [2]uintptr
	old    uint32
}

// The segment is the section .zdata. The text section is the first, a
// page after the headers.
//
//go:nosplit
func zdataFind(end, text uintptr) uintptr {
	base := text - 0x1000
	if *(*uint16)(unsafe.Pointer(base)) != 'M'|'Z'<<8 {
		zdataFail()
	}
	pe := base + uintptr(*(*uint32)(unsafe.Pointer(base + 0x3c)))
	s := pe + 24 + uintptr(*(*uint16)(unsafe.Pointer(pe + 20)))
	for n := *(*uint16)(unsafe.Pointer(pe + 6)); n > 0; n-- {
		const name = '.' | 'z'<<8 | 'd'<<16 | 'a'<<24 | 't'<<32 | 'a'<<40
		if *(*uint64)(unsafe.Pointer(s)) == name {
			return base + uintptr(*(*uint32)(unsafe.Pointer(s + 12)))
		}
		s += 40
	}
	zdataFail()
	return 0
}

//go:nosplit
func zdataNCPU() uintptr {
	o := &zdataMem.os
	zdataCall(uintptr(unsafe.Pointer(_GetProcessAffinityMask)), ^uintptr(0),
		uintptr(unsafe.Pointer(&o.mask[0])), uintptr(unsafe.Pointer(&o.mask[1])), 0, 0, 0)
	n := uintptr(0)
	for b := o.mask[0]; b != 0; b &= b - 1 {
		n++
	}
	return n
}

//go:nosplit
func zdataSpawn(i uintptr) {
	const stackSizeParamIsAReservation = 0x10000
	zdataMem.os.handle[i&(zdataThreads-1)] = zdataCall(uintptr(unsafe.Pointer(_CreateThread)),
		0, 64<<10, abi.FuncPCABI0(zdataThread), i, stackSizeParamIsAReservation, 0)
}

// zdataThread is what the threads run: it calls zdataWork.
func zdataThread()

// zdataCall calls a function of Windows's. It is usable without a g.
func zdataCall(fn, a1, a2, a3, a4, a5, a6 uintptr) uintptr

//go:nosplit
func zdataJoin(i uintptr) {
	h := zdataMem.os.handle[i&(zdataThreads-1)]
	if h == 0 {
		return // it could not be made, and the others did its work
	}
	zdataCall(uintptr(unsafe.Pointer(_WaitForSingleObject)), h, 0xffffffff, 0, 0, 0, 0)
	zdataCall(uintptr(unsafe.Pointer(_CloseHandle)), h, 0, 0, 0, 0, 0)
}

//go:nosplit
func zdataReadOnly(addr, n uintptr) bool {
	const pageReadOnly = 2
	return uint32(zdataCall(uintptr(unsafe.Pointer(_VirtualProtect)), addr, n, pageReadOnly,
		uintptr(unsafe.Pointer(&zdataMem.os.old)), 0, 0)) != 0
}

//go:nosplit
func zdataDone(base, n uintptr) {}

// zdataFail ends a program whose data is damaged.
//
//go:nosplit
func zdataFail() {
	for {
		zdataCall(uintptr(unsafe.Pointer(_ExitProcess)), 2, 0, 0, 0, 0, 0)
	}
}
