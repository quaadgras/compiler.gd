// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// The decompression of a program's data when it starts (the linker's -zdata).
// cmd/link/internal/zdata/decode.go is the same as this file, but for this comment and the package.

package runtime

// The format of a compressed chunk, see doc/gd/compressed-data.md.
//
// A chunk is a stream of bits, the low bit of a byte first, that holds
// blocks until the chunk's length is reached. A block is
//
//	24 bits: the number of sequences
//	 1 bit:  whether literals have a table for each position modulo 4
//	the lengths of the codes of each of the block's alphabets
//	the sequences: a length of literals, the literals, an offset, the
//	length of a match
//	a length of literals, and the literals
//
// Nothing here may use data with an initial value (no tables, no
// constants of floating point, no switch that becomes a jump table, no
// strings), allocate, or split the stack: zdataStart runs it before
// the program's data exists.
const (
	zdataBits     = 11 // of the longest code
	zdataMinMatch = 2
	zdataReps     = 3
	zdataNumLit   = 256
	zdataNumLen   = 64
	zdataNumOff   = zdataReps + zdataNumLen
	zdataNumAlign = 16

	// The alphabets.
	zdataLit   = 0 // and the 3 after it
	zdataLL    = 4
	zdataML    = 5
	zdataOff   = 6
	zdataAlign = 7

	zdataNumTables = 8
	// zdataPad is the number of bytes that must follow a chunk.
	zdataPad = 16
)

// A zdataState is what the decoder needs of memory.
type zdataState struct {
	tab  [zdataNumTables][1 << zdataBits]uint16 // symbol<<4 | length
	lens [zdataNumLit]uint8
	pos  int    // of the next byte of src to read
	bits uint64 // bits read but not used
	n    uint   // the number of them
	bad  bool
}

// fill makes at least 56 bits available.
//
//go:nosplit
func (z *zdataState) fill(src []byte) {
	p := z.pos
	if p+8 > len(src) {
		z.bad = true
		z.n = 63
		return
	}
	s := src[p : p+8]
	v := uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
		uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56
	z.bits |= v << (z.n & 63)
	z.pos = p + int((63-z.n)>>3)
	z.n |= 56
}

// get reads n (at most 32) bits.
//
//go:nosplit
func (z *zdataState) get(src []byte, n uint) int {
	if z.n < n {
		z.fill(src)
	}
	v := z.bits & (1<<(n&63) - 1)
	z.bits >>= n & 63
	z.n -= n
	return int(v)
}

// readTable reads the lengths of the codes of an alphabet of n symbols
// and makes its table.
//
//go:nosplit
func (z *zdataState) readTable(src []byte, t *[1 << zdataBits]uint16, n int) {
	prev := uint8(0)
	for i := 0; i < n; {
		l, rep := uint8(z.get(src, 4)), 1
		if l == 0 {
			rep = z.get(src, 8) + 1
		} else if l > zdataBits {
			// 12 to 15: the previous length again
			rep = (int(l)-12)*4 + z.get(src, 2) + 2
			l = prev
		}
		prev = l
		for ; rep > 0; rep-- {
			if i >= n {
				z.bad = true
				return
			}
			z.lens[i&(zdataNumLit-1)] = l
			i++
		}
		if z.bad {
			return
		}
	}
	for i := range t {
		t[i] = 0
	}
	code := uint(0)
	for l := uint(1); l <= zdataBits; l++ {
		for s := 0; s < n; s++ {
			if uint(z.lens[s&(zdataNumLit-1)]) != l {
				continue
			}
			if code >= 1<<zdataBits {
				z.bad = true
				return
			}
			// The bits of code, reversed.
			r, c := uint(0), code
			for i := 0; i < zdataBits; i++ {
				r = r<<1 | c&1
				c >>= 1
			}
			for ; r < 1<<zdataBits; r += 1 << l {
				t[r] = uint16(s)<<4 | uint16(l)
			}
			code += 1 << (zdataBits - l)
		}
	}
}

// decode decompresses src, which zdataPad bytes that are not part of it
// end, to dst, and reports whether src was well-formed.
//
//go:nosplit
func (z *zdataState) decode(dst, src []byte) bool {
	z.pos = 0
	z.bits = 0
	z.n = 0
	z.bad = false
	d := 0
	r0, r1, r2 := 1, 1, 1
	for d < len(dst) {
		nseq := z.get(src, 24)
		lit4 := z.get(src, 1)
		for i := 0; i <= 3*lit4; i++ {
			z.readTable(src, &z.tab[i&3], zdataNumLit)
		}
		z.readTable(src, &z.tab[zdataLL], zdataNumLen)
		z.readTable(src, &z.tab[zdataML], zdataNumLen)
		z.readTable(src, &z.tab[zdataOff], zdataNumOff)
		z.readTable(src, &z.tab[zdataAlign], zdataNumAlign)
		if z.bad {
			return false
		}
		mask := 3 * lit4
		start := d
		pos, bits, n := z.pos, z.bits, z.n
		for ; ; nseq-- {
			// The length of the literals.
			if n < 32 {
				if pos+8 > len(src) {
					return false
				}
				s := src[pos : pos+8]
				bits |= (uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
					uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56) << (n & 63)
				pos += int((63 - n) >> 3)
				n |= 56
			}
			x := z.tab[zdataLL][bits&(1<<zdataBits-1)]
			if x == 0 {
				return false
			}
			bits >>= x & 15
			n -= uint(x & 15)
			ll := int(x >> 4)
			if ll >= 16 {
				k := uint(ll-16)>>1 + 3
				ll = (2+ll&1)<<(k&31) + int(bits&(1<<(k&63)-1))
				bits >>= k & 63
				n -= k
			}
			if n > 63 || ll > len(dst)-d {
				return false
			}
			for e := d + ll; d < e; d++ {
				if n < zdataBits {
					if pos+8 > len(src) {
						return false
					}
					s := src[pos : pos+8]
					bits |= (uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
						uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56) << (n & 63)
					pos += int((63 - n) >> 3)
					n |= 56
				}
				x := z.tab[d&mask][bits&(1<<zdataBits-1)]
				if x == 0 {
					return false
				}
				bits >>= x & 15
				n -= uint(x & 15)
				dst[d] = byte(x >> 4)
			}
			if nseq == 0 {
				break
			}

			// The offset.
			if n < 40 {
				if pos+8 > len(src) {
					return false
				}
				s := src[pos : pos+8]
				bits |= (uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
					uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56) << (n & 63)
				pos += int((63 - n) >> 3)
				n |= 56
			}
			x = z.tab[zdataOff][bits&(1<<zdataBits-1)]
			if x == 0 {
				return false
			}
			bits >>= x & 15
			n -= uint(x & 15)
			off := r0
			if c := int(x >> 4); c != 0 {
				if c == 1 {
					off = r1
				} else {
					if c == 2 {
						off = r2
					} else if c -= zdataReps; c < 16 {
						off = c + 1
					} else {
						k := uint(c-16)>>1 + 3
						off = 2 + c&1
						if k < 4 {
							off = off<<3 + int(bits&7) + 1
							bits >>= 3
							n -= 3
						} else {
							k -= 4
							off = off<<(k&31) + int(bits&(1<<(k&63)-1))
							bits >>= k & 63
							n -= k
							x := z.tab[zdataAlign][bits&(1<<zdataBits-1)]
							if x == 0 {
								return false
							}
							bits >>= x & 15
							n -= uint(x & 15)
							off = off<<4 + int(x>>4) + 1
						}
					}
					r2 = r1
				}
				r1 = r0
				r0 = off
			}

			// The length of the match.
			if n < 32 {
				if pos+8 > len(src) {
					return false
				}
				s := src[pos : pos+8]
				bits |= (uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
					uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56) << (n & 63)
				pos += int((63 - n) >> 3)
				n |= 56
			}
			x = z.tab[zdataML][bits&(1<<zdataBits-1)]
			if x == 0 {
				return false
			}
			bits >>= x & 15
			n -= uint(x & 15)
			ml := int(x >> 4)
			if ml >= 16 {
				k := uint(ml-16)>>1 + 3
				ml = (2+ml&1)<<(k&31) + int(bits&(1<<(k&63)-1))
				bits >>= k & 63
				n -= k
			}
			ml += zdataMinMatch
			if n > 63 || off > d || ml > len(dst)-d {
				return false
			}
			m, e := d-off, d+ml
			if off >= 8 {
				for e-d >= 8 {
					f, t := dst[m:m+8], dst[d:d+8]
					v := uint64(f[0]) | uint64(f[1])<<8 | uint64(f[2])<<16 | uint64(f[3])<<24 |
						uint64(f[4])<<32 | uint64(f[5])<<40 | uint64(f[6])<<48 | uint64(f[7])<<56
					t[0], t[1], t[2], t[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
					t[4], t[5], t[6], t[7] = byte(v>>32), byte(v>>40), byte(v>>48), byte(v>>56)
					m += 8
					d += 8
				}
			}
			for d < e {
				dst[d] = dst[m]
				m++
				d++
			}
		}
		z.pos, z.bits, z.n = pos, bits, n
		if d == start {
			return false
		}
	}
	return !z.bad
}
