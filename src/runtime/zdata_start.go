// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux && (amd64 || arm64)) || (windows && amd64) || (darwin && (amd64 || arm64))

package runtime

import (
	"internal/runtime/atomic"
	"unsafe"
)

// A zdataHeader begins the segment the linker's -zdata adds to a
// program, which zdataFind finds. The chunks and the read-only ranges
// follow it. cmd/link/internal/ld/zdata.go writes it. Addresses are those
// the program is linked at.
type zdataHeader struct {
	magic   uint64
	self    uint64 // address of the header
	size    uint64 // of the segment
	nchunk  uint64
	nrodata uint64
	_       uint64
}

type zdataChunk struct {
	dst    uintptr
	len    uintptr
	src    uintptr // from the header
	srclen uintptr // the same as len if it is not compressed
	reloc  uintptr // from the header
	nreloc uintptr // pointers in the chunk, that move with the program
}

type zdataRange struct{ addr, len uintptr }

const (
	zdataMagic = 0x31617461647a6467 // "gdzdata1"

	// The decoder's threads. Those but the first are made for it, and end
	// before the program starts: nothing of the runtime's knows of them.
	zdataThreads = 8
	// A thread for each so many bytes.
	zdataPerThread = 2 << 20
)

// zdataMem is memory of the decoder's, zero in the file.
var zdataMem struct {
	state   [zdataThreads]zdataState
	os      zdataOS
	base    uintptr // of the segment
	slide   uintptr // from where the program is linked to where it is
	threads uintptr
	next    atomic.Uint32
	fail    atomic.Uint32
}

// The entry point of a program linked with -zdata calls zdataStart,
// zdataWork(0) and zdataFinish, before anything else: the data of the
// program, read-only and writable, is zero until they have. They have no
// g. (They are three for what is below each not to be too much stack for
// functions that are nosplit.)

// zdataStart makes the threads. It is given the addresses of runtime.end
// and runtime.text.
//
//go:nosplit
//go:nowritebarrierrec
func zdataStart(end, text uintptr) {
	m := &zdataMem
	m.base = zdataFind(end, text)
	h := (*zdataHeader)(unsafe.Pointer(m.base))
	if h.magic != zdataMagic {
		zdataFail()
	}
	m.slide = m.base - uintptr(h.self)
	p := m.base + unsafe.Sizeof(zdataHeader{})
	size := uintptr(0)
	for i := uint64(0); i < h.nchunk; i++ {
		size += (*zdataChunk)(unsafe.Pointer(p)).len
		p += unsafe.Sizeof(zdataChunk{})
	}
	n := min(size/zdataPerThread+1, uintptr(h.nchunk), zdataThreads)
	if n > 1 {
		n = min(n, zdataNCPU())
	}
	for i := uintptr(1); i < n; i++ {
		zdataSpawn(i)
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
		zdataJoin(i)
	}
	if m.fail.Load() != 0 {
		zdataFail()
	}
	h := (*zdataHeader)(unsafe.Pointer(m.base))
	p := m.base + unsafe.Sizeof(zdataHeader{}) + uintptr(h.nchunk)*unsafe.Sizeof(zdataChunk{})
	for n := h.nrodata; n > 0; n-- {
		r := (*zdataRange)(unsafe.Pointer(p))
		p += unsafe.Sizeof(zdataRange{})
		if !zdataReadOnly(r.addr+m.slide, r.len) {
			zdataFail()
		}
	}
	zdataDone(m.base, uintptr(h.size))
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
		to := c.dst + m.slide
		if c.srclen == c.len {
			memmove(unsafe.Pointer(to), unsafe.Pointer(base+c.src), c.len)
		} else {
			dst := unsafe.Slice((*byte)(unsafe.Pointer(to)), int(c.len))
			src := unsafe.Slice((*byte)(unsafe.Pointer(base+c.src)), int(c.srclen))
			if !m.state[i&(zdataThreads-1)].decode(dst, src) {
				m.fail.Store(1)
				continue
			}
		}
		if m.slide == 0 {
			continue
		}
		// Each pointer is a number of bytes after the one before it:
		// an even number is 4 times them, an odd one twice them and 1.
		p := base + c.reloc
		for k := c.nreloc; k > 0; k-- {
			v := uintptr(0)
			for s := uint(0); ; s += 7 {
				b := *(*byte)(unsafe.Pointer(p))
				p++
				v |= uintptr(b&127) << (s & 63)
				if b < 128 {
					break
				}
			}
			if v&1 == 0 {
				to += v << 2
			} else {
				to += v >> 1
			}
			*(*uintptr)(unsafe.Pointer(to)) += m.slide
		}
	}
}
