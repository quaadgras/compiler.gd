// asmcheck

//go:build !goexperiment.sharing

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegen

// gd: a string or a slice in the stack is no other goroutine's, and is
// loaded and stored a word at a time, with no 16-byte access and no test
// of runtime.stringAtomic (doc/gd/sharing.md), also where it is reached
// through a pointer that is only known to be the stack's once the
// function is built, as the receiver of an inlined method is.

type lazyBuf struct {
	s       string
	buf     []byte
	r, w    int
	x, y, z int // (too many fields for the variable to be in registers)
}

func stackStringSlice(s string, buf []byte) int {
	var b lazyBuf
	b.s = s
	b.buf = buf
	p := &b
	n := 0
	for p.r < len(s) {
		// amd64:-`.*runtime[.]stringAtomic` -`.*runtime[.]stringload16`
		n += int(p.s[p.r])
		// amd64:-`.*runtime[.]stringAtomic` -`.*runtime[.]stringstore16`
		p.buf = p.buf[:p.w]
		p.r++
		p.w++
	}
	return n + len(p.buf)
}

// What is not the stack's is still loaded and stored whole.

func heapString(p *lazyBuf, s string) string {
	// amd64/v1:`.*runtime[.]stringAtomic` `.*runtime[.]stringload16`
	// amd64/v3:-`.*runtime[.]stringAtomic` `MOVUPS`
	t := p.s
	// amd64/v1:`.*runtime[.]stringAtomic` `.*runtime[.]stringstore16`
	// amd64/v3:-`.*runtime[.]stringAtomic` `MOVUPS`
	p.s = s
	return t
}
