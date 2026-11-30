// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package zdata compresses the data of programs for the linker's -zdata.
package zdata

import (
	"math"
	"math/bits"
	"sort"
)

// ChunkSize is the length of the data compressed on its own.
const ChunkSize = 4 << 20

const (
	blockSize = 256 << 10
	niceLen   = 160 // a match as long is taken without looking for a better
	depth     = 48  // candidates the match finder looks at
	minFind   = 3   // the shortest match the finder looks for
	priceUnit = 32  // the price of a bit
)

// Pad is the number of bytes that must follow a compressed chunk.
const Pad = zdataPad

// Decompress decompresses src, followed by Pad bytes, to dst.
func Decompress(dst, src []byte) bool {
	return new(zdataState).decode(dst, src)
}

// Compress compresses src, of at most ChunkSize bytes. The result
// includes the Pad bytes.
func Compress(src []byte) []byte {
	if len(src) > ChunkSize {
		panic("zdata: chunk too large")
	}
	e := &encoder{src: src, f: newFinder(src), reps: [zdataReps]int32{1, 1, 1}}
	e.nodes = make([]node, min(blockSize, len(src))+1)
	e.st.init()
	for pos := 0; pos < len(src); pos += blockSize {
		e.block(pos, min(pos+blockSize, len(src)))
	}
	e.w.flush()
	return append(e.w.out, make([]byte, zdataPad)...)
}

// A finder finds matches with binary trees of the positions that
// have the same hash of 4 bytes, as LZMA's bt4 does.
type finder struct {
	src   []byte
	head3 []int32
	head4 []int32
	child []int32 // 2 for each position
}

const (
	hash3Bits = 16
	hash4Bits = 20
)

type match struct{ len, off int32 }

func newFinder(src []byte) *finder {
	f := &finder{src: src, head3: make([]int32, 1<<hash3Bits), head4: make([]int32, 1<<hash4Bits), child: make([]int32, 2*len(src))}
	for i := range f.head3 {
		f.head3[i] = -1
	}
	for i := range f.head4 {
		f.head4[i] = -1
	}
	return f
}

// matchLen is the length of what src has at both a and b, a < b, of at
// most the end's and max.
func matchLen(src []byte, a, b, max int) int {
	n := 0
	if m := len(src) - b; max > m {
		max = m
	}
	for n+8 <= max {
		x := le64(src[a+n:]) ^ le64(src[b+n:])
		if x != 0 {
			return n + bits.TrailingZeros64(x)>>3
		}
		n += 8
	}
	for n < max && src[a+n] == src[b+n] {
		n++
	}
	return n
}

func le64(b []byte) uint64 {
	_ = b[7]
	return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56
}

// find adds the position i and appends the matches there, each longer
// than the one before it and the nearest of its length.
func (f *finder) find(i int, ms []match) []match {
	src := f.src
	if i+4 > len(src) {
		return ms
	}
	v := uint32(src[i]) | uint32(src[i+1])<<8 | uint32(src[i+2])<<16 | uint32(src[i+3])<<24
	h3 := v << 8 * 0x9E3779B1 >> (32 - hash3Bits)
	h4 := v * 0x9E3779B1 >> (32 - hash4Bits)
	best := minFind - 1
	if c := f.head3[h3]; c >= 0 && i-int(c) < 1<<16 {
		if l := matchLen(src, int(c), i, niceLen); l > best {
			best = l
			ms = append(ms, match{int32(l), int32(i) - c})
		}
	}
	f.head3[h3] = int32(i)
	c := int(f.head4[h4])
	f.head4[h4] = int32(i)

	lo, hi := &f.child[2*i], &f.child[2*i+1]
	lolen, hilen := 0, 0
	for d := depth; c >= 0 && d > 0; d-- {
		l := min(lolen, hilen)
		l += matchLen(src, c+l, i+l, niceLen-l)
		if l > best {
			best = l
			ms = append(ms, match{int32(l), int32(i - c)})
		}
		if l >= niceLen || i+l >= len(src) {
			*lo, *hi = f.child[2*c], f.child[2*c+1]
			return ms
		}
		if src[c+l] < src[i+l] {
			*lo = int32(c)
			lo = &f.child[2*c+1]
			lolen = l
			c = int(*lo)
		} else {
			*hi = int32(c)
			hi = &f.child[2*c]
			hilen = l
			c = int(*hi)
		}
	}
	*lo, *hi = -1, -1
	return ms
}

// lenCode is the symbol of a number and the number of bits that follow it.
func lenCode(v int) (code, extra int) {
	if v < 16 {
		return v, 0
	}
	e := bits.Len(uint(v)) - 1
	return 16 + (e-4)*2 + v>>(e-1)&1, e - 1
}

// A seq is literals and the match after them.
type seq struct {
	ll, ml int32
	code   int32 // an index of a previous offset, or zdataReps
	off    int32
}

var alphabetSize = [zdataNumTables]int{
	zdataNumLit, zdataNumLit, zdataNumLit, zdataNumLit,
	zdataNumLen, zdataNumLen, zdataNumOff, zdataNumAlign,
}

// stats are the numbers of the symbols of a block.
type stats [zdataNumTables][zdataNumLit]uint32

// prices are what symbols cost.
type prices struct {
	lit    [4][zdataNumLit]int32
	ll, ml [zdataNumLen]int32 // with the bits that follow
	off    [zdataNumOff]int32
	align  [zdataNumAlign]int32
	llTab  [1 << 11]int32
	mlTab  [1 << 11]int32
}

func (st *stats) init() {
	for t := range st {
		for s := 0; s < alphabetSize[t]; s++ {
			st[t][s] = 1
		}
	}
	st[zdataOff][0], st[zdataOff][1], st[zdataOff][2] = 20, 8, 4
	for s := 0; s < 16; s++ {
		st[zdataLL][s] = uint32(40 / (s + 1))
		st[zdataML][s] = 20
		st[zdataLL][s]++
	}
}

func symPrices(dst []int32, n []uint32) {
	total := 0.0
	for _, c := range n {
		total += float64(c) + 0.3
	}
	for s, c := range n {
		p := math.Log2(total / (float64(c) + 0.3))
		dst[s] = int32(min(max(p, 1), zdataBits+1) * priceUnit)
	}
}

func (p *prices) set(st *stats) {
	for t := 0; t < 4; t++ {
		symPrices(p.lit[t][:], st[zdataLit+t][:zdataNumLit])
	}
	symPrices(p.ll[:], st[zdataLL][:zdataNumLen])
	symPrices(p.ml[:], st[zdataML][:zdataNumLen])
	symPrices(p.off[:], st[zdataOff][:zdataNumOff])
	symPrices(p.align[:], st[zdataAlign][:zdataNumAlign])
	for c := 16; c < zdataNumLen; c++ {
		x := int32((c-16)>>1+3) * priceUnit
		p.ll[c] += x
		p.ml[c] += x
		if x >= 4*priceUnit {
			x -= 4 * priceUnit
		}
		p.off[zdataReps+c] += x
	}
	for v := range p.llTab {
		c, _ := lenCode(v)
		p.llTab[v], p.mlTab[v] = p.ll[c], p.ml[c]
	}
}

func (p *prices) llPrice(v int) int32 {
	if v < len(p.llTab) {
		return p.llTab[v]
	}
	c, _ := lenCode(v)
	return p.ll[c]
}

func (p *prices) mlPrice(ml int) int32 {
	v := ml - zdataMinMatch
	if v < len(p.mlTab) {
		return p.mlTab[v]
	}
	c, _ := lenCode(v)
	return p.ml[c]
}

func (p *prices) offPrice(off int) int32 {
	c, x := lenCode(off - 1)
	pr := p.off[zdataReps+c]
	if x >= 4 {
		pr += p.align[(off-1)&15]
	}
	return pr
}

// A node is the cheapest way known to reach a position of a block.
type node struct {
	price int32
	ll    int32 // literals before the position, 0 after a match
	ml    int32 // of the match that ends here, 0 for a literal
	code  int32
	reps  [zdataReps]int32
}

type encoder struct {
	src   []byte
	f     *finder
	reps  [zdataReps]int32
	st    stats
	pr    prices
	nodes []node
	ms    []match
	mend  []int32 // of each position's matches in ms
	seqs  []seq
	tail  int
	w     bitWriter
}

func useRep(reps [zdataReps]int32, code int32, off int32) [zdataReps]int32 {
	switch code {
	case 0:
		return reps
	case 1:
		return [zdataReps]int32{reps[1], reps[0], reps[2]}
	}
	return [zdataReps]int32{off, reps[0], reps[1]}
}

func (e *encoder) block(start, end int) {
	e.ms = e.ms[:0]
	e.mend = e.mend[:0]
	for i := start; i < end; i++ {
		e.ms = e.f.find(i, e.ms)
		e.mend = append(e.mend, int32(len(e.ms)))
	}
	for pass := 0; pass < 2; pass++ {
		e.pr.set(&e.st)
		e.parse(start, end)
		e.count(start)
	}
	e.write(start)
	// The next block begins with this one's statistics.
	for _, s := range e.seqs {
		e.reps = useRep(e.reps, s.code, s.off)
	}
	for t := range e.st {
		for s := range e.st[t] {
			e.st[t][s] = (e.st[t][s] + 3) / 4
		}
	}
}

// parse finds the cheapest sequences for src[start:end].
func (e *encoder) parse(start, end int) {
	const infinity = math.MaxInt32
	src, p := e.src[:end], &e.pr
	n := end - start
	nodes := e.nodes[:n+1]
	for i := range nodes {
		nodes[i].price = infinity
	}
	nodes[0] = node{price: p.llPrice(0), reps: e.reps}
	for i := 0; i < n; i++ {
		nd := &nodes[i]
		if nd.price == infinity {
			continue
		}
		pos := start + i
		// A literal.
		pr := nd.price + p.lit[pos&3][src[pos]] + p.llPrice(int(nd.ll)+1) - p.llPrice(int(nd.ll))
		if nx := &nodes[i+1]; pr < nx.price {
			*nx = node{price: pr, ll: nd.ll + 1, reps: nd.reps}
		}
		relax := func(ml int, price, code, off int32) {
			nx := &nodes[i+ml]
			if pr := price + p.mlPrice(ml); pr < nx.price {
				*nx = node{price: pr, ml: int32(ml), code: code, reps: useRep(nd.reps, code, off)}
			}
		}
		base := nd.price + p.llPrice(0)
		long := false
		maxRep := zdataMinMatch - 1
		for r, off := range nd.reps {
			if int(off) > pos || r == 1 && off == nd.reps[0] || r == 2 && (off == nd.reps[0] || off == nd.reps[1]) {
				continue
			}
			l := matchLen(src, pos-int(off), pos, n)
			pr := base + p.off[r]
			if l >= niceLen {
				relax(l, pr, int32(r), off)
				i += l - 1
				long = true
				break
			}
			for k := zdataMinMatch; k <= l; k++ {
				relax(k, pr, int32(r), off)
			}
			maxRep = max(maxRep, l)
		}
		if long {
			continue
		}
		m0 := int32(0)
		if i > 0 {
			m0 = e.mend[i-1]
		}
		k := minFind
		for _, m := range e.ms[m0:e.mend[i]] {
			l := int(m.len)
			if l >= niceLen {
				l += matchLen(src, pos-int(m.off)+l, min(pos+l, end), n)
			}
			l = min(l, n-i)
			if l < minFind {
				continue
			}
			pr := base + p.offPrice(int(m.off))
			if l >= niceLen {
				relax(l, pr, zdataReps, m.off)
				i += l - 1
				break
			}
			for ; k <= l; k++ {
				relax(k, pr, zdataReps, m.off)
			}
		}
	}

	// Read the sequences backwards.
	e.seqs = e.seqs[:0]
	i := n
	e.tail = int(nodes[n].ll)
	i -= e.tail
	for i > 0 {
		nd := &nodes[i]
		i -= int(nd.ml)
		ll := nodes[i].ll
		if nodes[i].ml != 0 {
			ll = 0
		}
		e.seqs = append(e.seqs, seq{ll: ll, ml: nd.ml, code: nd.code, off: nd.reps[0]})
		i -= int(ll)
	}
	for a, b := 0, len(e.seqs)-1; a < b; a, b = a+1, b-1 {
		e.seqs[a], e.seqs[b] = e.seqs[b], e.seqs[a]
	}
}

func (e *encoder) count(start int) {
	st := &e.st
	*st = stats{}
	pos := start
	lits := func(n int) {
		c, _ := lenCode(n)
		st[zdataLL][c]++
		for ; n > 0; n-- {
			st[zdataLit+pos&3][e.src[pos]]++
			pos++
		}
	}
	for _, s := range e.seqs {
		lits(int(s.ll))
		c, _ := lenCode(int(s.ml) - zdataMinMatch)
		st[zdataML][c]++
		if s.code < zdataReps {
			st[zdataOff][s.code]++
		} else {
			c, x := lenCode(int(s.off) - 1)
			st[zdataOff][zdataReps+c]++
			if x >= 4 {
				st[zdataAlign][(s.off-1)&15]++
			}
		}
		pos += int(s.ml)
	}
	lits(e.tail)
}

// codeLens computes the lengths, of at most zdataBits, of a Huffman code.
func codeLens(n []uint32) []uint8 {
	type item struct {
		n    uint64
		syms []int
	}
	lens := make([]uint8, len(n))
	var leaves []item
	for s, c := range n {
		if c > 0 {
			leaves = append(leaves, item{uint64(c), []int{s}})
		}
	}
	if len(leaves) == 1 {
		lens[leaves[0].syms[0]] = 1
	}
	if len(leaves) < 2 {
		return lens
	}
	sort.SliceStable(leaves, func(i, j int) bool { return leaves[i].n < leaves[j].n })
	// Package-merge.
	var pkgs []item
	for l := 0; l < zdataBits; l++ {
		var merged []item
		a, b := leaves, pkgs
		for len(a) > 0 || len(b) > 0 {
			if len(b) == 0 || len(a) > 0 && a[0].n <= b[0].n {
				merged, a = append(merged, a[0]), a[1:]
			} else {
				merged, b = append(merged, b[0]), b[1:]
			}
		}
		if l == zdataBits-1 {
			for _, it := range merged[:2*len(leaves)-2] {
				for _, s := range it.syms {
					lens[s]++
				}
			}
			break
		}
		pkgs = pkgs[:0:0]
		for i := 0; i+1 < len(merged); i += 2 {
			x, y := merged[i], merged[i+1]
			pkgs = append(pkgs, item{x.n + y.n, append(append([]int(nil), x.syms...), y.syms...)})
		}
	}
	return lens
}

// codes are the codes of the lengths, the low bit first.
func codes(lens []uint8) []uint16 {
	cs := make([]uint16, len(lens))
	code := uint(0)
	for l := uint(1); l <= zdataBits; l++ {
		for s, x := range lens {
			if uint(x) == l {
				cs[s] = bits.Reverse16(uint16(code)) >> (16 - zdataBits)
				code += 1 << (zdataBits - l)
			}
		}
	}
	return cs
}

type bitWriter struct {
	out  []byte
	bits uint64
	n    uint
}

func (w *bitWriter) put(v int, n uint) {
	w.bits |= uint64(v) << w.n
	w.n += n
	for w.n >= 8 {
		w.out = append(w.out, byte(w.bits))
		w.bits >>= 8
		w.n -= 8
	}
}

func (w *bitWriter) flush() {
	if w.n > 0 {
		w.put(0, 8-w.n)
	}
}

// putLens writes the lengths of codes, as readTable reads them.
func (w *bitWriter) putLens(lens []uint8) {
	for i := 0; i < len(lens); {
		l := lens[i]
		run := 1
		for i+run < len(lens) && lens[i+run] == l {
			run++
		}
		i += run
		if l == 0 {
			for ; run > 0; run -= min(run, 256) {
				w.put(0, 4)
				w.put(min(run, 256)-1, 8)
			}
			continue
		}
		w.put(int(l), 4)
		for run--; run > 0; {
			if run == 1 {
				w.put(int(l), 4)
				break
			}
			k := min(run, 17)
			w.put(12+(k-2)>>2, 4)
			w.put((k-2)&3, 2)
			run -= k
		}
	}
}

func (w *bitWriter) lensCost(lens []uint8) int {
	var c bitWriter
	c.putLens(lens)
	return len(c.out)*8 + int(c.n)
}

func (e *encoder) write(start int) {
	w := &e.w
	var lens [zdataNumTables][]uint8
	var cs [zdataNumTables][]uint16
	for t := range lens {
		lens[t] = codeLens(e.st[t][:alphabetSize[t]])
	}
	// One table for all the literals, or four?
	var all [zdataNumLit]uint32
	cost4 := 0
	for t := 0; t < 4; t++ {
		cost4 += w.lensCost(lens[t])
		for s, c := range e.st[t] {
			all[s] += c
			cost4 += int(c) * int(lens[t][s])
		}
	}
	one := codeLens(all[:])
	cost1 := w.lensCost(one)
	for s, c := range all {
		cost1 += int(c) * int(one[s])
	}
	lit4 := 1
	if cost1 <= cost4 {
		lit4 = 0
		for t := 0; t < 4; t++ {
			lens[t] = one
		}
	}
	for t := range lens {
		cs[t] = codes(lens[t])
	}

	w.put(len(e.seqs), 24)
	w.put(lit4, 1)
	for t := range lens {
		if t >= 1 && t < 4 && lit4 == 0 {
			continue
		}
		w.putLens(lens[t])
	}
	sym := func(t, s int) { w.put(int(cs[t][s]), uint(lens[t][s])) }
	num := func(t, v int) {
		c, x := lenCode(v)
		sym(t, c)
		w.put(v&(1<<x-1), uint(x))
	}
	pos := start
	lits := func(n int) {
		num(zdataLL, n)
		for ; n > 0; n-- {
			sym(zdataLit+pos&3, int(e.src[pos]))
			pos++
		}
	}
	for _, s := range e.seqs {
		lits(int(s.ll))
		if s.code < zdataReps {
			sym(zdataOff, int(s.code))
		} else {
			v := int(s.off) - 1
			c, x := lenCode(v)
			sym(zdataOff, zdataReps+c)
			if x < 4 {
				w.put(v&(1<<x-1), uint(x))
			} else {
				w.put(v&(1<<x-1)>>4, uint(x-4))
				sym(zdataAlign, v&15)
			}
		}
		num(zdataML, int(s.ml)-zdataMinMatch)
		pos += int(s.ml)
	}
	lits(e.tail)
}
