// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && amd64

package runtime

import (
	"internal/runtime/atomic"
	"internal/runtime/syscall/linux"
	"unsafe"
)

// Native memory (what a library that was loaded, or the system for it,
// owns) has no bounds that the runtime is told of. What it has is the
// mapping that it is in, which the kernel knows: a pointer of native
// code's is taken to be to bytes from where it points to the end of its
// mapping, or to the first that is Go's (the kernel joins mappings that
// meet, and one of Go's may be next to one of native code's). So C that
// is given such a pointer cannot go through it to Go's memory, nor to
// what is not mapped.

// procmapQuery is Linux's struct procmap_query (linux/fs.h, 6.11).
type procmapQuery struct {
	size, queryFlags, queryAddr   uint64
	vmaStart, vmaEnd, vmaFlags    uint64
	vmaPageSize, vmaOffset, inode uint64
	devMajor, devMinor            uint32
	vmaNameSize, buildIDSize      uint32
	vmaNameAddr, buildIDAddr      uint64
}

const _PROCMAP_QUERY = 3<<30 | uint64(unsafe.Sizeof(procmapQuery{}))<<16 | 'f'<<8 | 17

// cMapsFd is a descriptor of /proc/self/maps, opened the first time: 0
// before, -1 if there is none, or the kernel has no PROCMAP_QUERY.
var cMapsFd atomic.Int32

// cNativeExtent returns the number of bytes from a on of native memory,
// if a is an address of it that is mapped.
func cNativeExtent(a uintptr) (after uintptr, ok bool) {
	fd := cMapsFd.Load()
	if fd == 0 {
		fd = open(&[]byte("/proc/self/maps\x00")[0], _O_RDONLY|_O_CLOEXEC, 0)
		if fd <= 0 {
			fd = -1
		} else {
			fd = int32(linux.HighFD(int(fd)))
		}
		if !cMapsFd.CompareAndSwap(0, fd) {
			if fd > 0 {
				closefd(fd)
			}
			fd = cMapsFd.Load()
		}
	}
	if fd < 0 {
		// No way to know the mapping: as far as the page goes.
		return alignUp(a+1, physPageSize) - a, true
	}
	q := procmapQuery{size: uint64(unsafe.Sizeof(procmapQuery{})), queryAddr: uint64(a)}
	_, _, e := linux.Syscall6(16 /* ioctl */, uintptr(fd), uintptr(_PROCMAP_QUERY), uintptr(noescape(unsafe.Pointer(&q))), 0, 0, 0)
	switch e {
	case 0:
	case 25 /* ENOTTY: before 6.11 */, 22 /* EINVAL */ :
		cMapsFd.Store(-1)
		return alignUp(a+1, physPageSize) - a, true
	default:
		// Not mapped (ENOENT).
		return 0, false
	}
	if q.vmaFlags&1 == 0 || uintptr(q.vmaStart) > a || a >= uintptr(q.vmaEnd) {
		// Not to be read (a guard page), or not what was asked.
		return 0, false
	}
	return rtMemNext(a, uintptr(q.vmaEnd)) - a, true
}
