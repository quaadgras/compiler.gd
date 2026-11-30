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

// A zdataHeader begins the segment the linker's -zdata adds to a
// program, the first 64 kB boundary at or after runtime.end. The chunks and
// the read-only ranges follow it. cmd/link/internal/ld/zdata.go writes it.
type zdataHeader struct {
	magic   uint64
	size    uint64 // of the segment
	nchunk  uint64
	nrodata uint64
}

type zdataChunk struct {
	dst    uintptr
	len    uintptr
	src    uintptr // from the header
	srclen uintptr // the same as len if it is not compressed
}

type zdataRange struct{ addr, len uintptr }

const (
	zdataMagic = 0x31617461647a6467 // "gdzdata1"

	zdataSysMunmap           = 11*goarch.IsAmd64 + 215*goarch.IsArm64
	zdataSysFutex            = 202*goarch.IsAmd64 + 98*goarch.IsArm64
	zdataSysSchedGetaffinity = 204*goarch.IsAmd64 + 123*goarch.IsArm64
	zdataSysExitGroup        = 231*goarch.IsAmd64 + 94*goarch.IsArm64

	// The largest page of the architectures.
	zdataAlign64K = 64 << 10
)

// The decoder's threads. Those but the first are made for it, and end
// before the program starts: nothing of the runtime's knows of them.
const (
	zdataThreads = 8
	zdataStack   = 16 << 10
	// A thread for each so many bytes.
	zdataPerThread = 2 << 20
)

// zdataMem is memory of the decoder's, zero in the file.
var zdataMem struct {
	state   [zdataThreads]zdataState
	stack   [zdataThreads][zdataStack]byte
	tid     [zdataThreads]uint32
	cpus    [1024]byte // a set
	base    uintptr    // of the segment
	threads uintptr
	next    atomic.Uint32
	fail    atomic.Uint32
}

// The entry point of a program linked with -zdata calls zdataStart,
// zdataWork(0) and zdataFinish, before anything else: the data of the
// program, read-only and writable, is zero until they have. They have no
// g. (They are three for what is below each not to be too much stack for
// functions that are nosplit.)

// zdataStart makes the threads.
//
//go:nosplit
//go:nowritebarrierrec
func zdataStart(end uintptr) {
	m := &zdataMem
	m.base = (end + zdataAlign64K - 1) &^ (zdataAlign64K - 1)
	h := (*zdataHeader)(unsafe.Pointer(m.base))
	if h.magic != zdataMagic {
		zdataFail()
	}
	p := m.base + unsafe.Sizeof(zdataHeader{})
	size := uintptr(0)
	for i := uint64(0); i < h.nchunk; i++ {
		size += (*zdataChunk)(unsafe.Pointer(p)).len
		p += unsafe.Sizeof(zdataChunk{})
	}

	n := min(size/zdataPerThread+1, uintptr(h.nchunk), zdataThreads)
	if n > 1 {
		ncpu := uintptr(0)
		r, _, e := linux.Syscall6(zdataSysSchedGetaffinity, 0, unsafe.Sizeof(m.cpus), uintptr(unsafe.Pointer(&m.cpus)), 0, 0, 0)
		if e == 0 && r <= unsafe.Sizeof(m.cpus) {
			for i := uintptr(0); i < r; i++ {
				for b := m.cpus[i&1023]; b != 0; b &= b - 1 {
					ncpu++
				}
			}
		}
		n = min(n, ncpu)
	}
	for i := uintptr(1); i < n; i++ {
		// The top of the stack is room for the spills of zdataWork's argument.
		top := uintptr(unsafe.Pointer(&m.stack[i&(zdataThreads-1)])) + zdataStack - 64
		zdataClone(top&^15, uintptr(unsafe.Pointer(&m.tid[i&(zdataThreads-1)])), i)
	}
	m.threads = n
}

// zdataFinish waits for the threads, and makes read-only what is.
//
//go:nosplit
//go:nowritebarrierrec
func zdataFinish() {
	m := &zdataMem
	for i := uintptr(1); i < m.threads; i++ {
		// The kernel zeroes it when the thread ends.
		t := &m.tid[i&(zdataThreads-1)]
		for {
			v := atomic.Load(t)
			if v == 0 {
				break
			}
			linux.Syscall6(zdataSysFutex, uintptr(unsafe.Pointer(t)), 0, uintptr(v), 0, 0, 0)
		}
	}
	if m.fail.Load() != 0 {
		zdataFail()
	}

	h := (*zdataHeader)(unsafe.Pointer(m.base))
	p := m.base + unsafe.Sizeof(zdataHeader{}) + uintptr(h.nchunk)*unsafe.Sizeof(zdataChunk{})
	for n := h.nrodata; n > 0; n-- {
		r := (*zdataRange)(unsafe.Pointer(p))
		p += unsafe.Sizeof(zdataRange{})
		if _, _, e := linux.Syscall6(linux.SYS_MPROTECT, r.addr, r.len, _PROT_READ, 0, 0, 0); e != 0 {
			zdataFail()
		}
	}
	linux.Syscall6(zdataSysMunmap, m.base, uintptr(h.size), 0, 0, 0, 0)
}

// zdataWork decompresses chunks, as the thread i, until there are no more.
//
//go:nosplit
//go:nowritebarrierrec
func zdataWork(i uintptr) {
	m := &zdataMem
	base := m.base
	h := (*zdataHeader)(unsafe.Pointer(base))
	for {
		n := m.next.Add(1) - 1
		if uint64(n) >= h.nchunk {
			return
		}
		c := (*zdataChunk)(unsafe.Pointer(base + unsafe.Sizeof(zdataHeader{}) + uintptr(n)*unsafe.Sizeof(zdataChunk{})))
		if c.srclen == c.len {
			memmove(unsafe.Pointer(c.dst), unsafe.Pointer(base+c.src), c.len)
			continue
		}
		dst := unsafe.Slice((*byte)(unsafe.Pointer(c.dst)), int(c.len))
		src := unsafe.Slice((*byte)(unsafe.Pointer(base+c.src)), int(c.srclen))
		if !m.state[i&(zdataThreads-1)].decode(dst, src) {
			m.fail.Store(1)
		}
	}
}

// zdataClone starts a thread that calls zdataWork(i) on the stack that
// ends at top and ends, for the kernel to zero *tid then. Without it,
// the others do its work. (rt0_linux_*.s)
func zdataClone(top, tid, i uintptr) int

// zdataFail ends a program whose data is damaged.
//
//go:nosplit
func zdataFail() {
	for {
		linux.Syscall6(zdataSysExitGroup, 2, 0, 0, 0, 0, 0)
	}
}
