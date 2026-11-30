// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ld

import (
	"bytes"
	"cmd/internal/codesign"
	imacho "cmd/internal/macho"
	"cmd/internal/sys"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// A zdataSeg is a segment of a Mach-O file, or a piece of one.
type zdataSeg struct {
	name              string
	vaddr, vsize      uint64
	off, filesize     uint64
	maxprot, initprot uint32
	flags             uint32
	sects             []zdataSect

	data     []byte // what the file has of it
	compress bool   // it is to be zero in the file
}

type zdataSect struct {
	name, seg  string
	addr, size uint64
	off, align uint32
	flags      uint32
	res        [3]uint32
	isZero     bool
}

const (
	zdataMachoPage = 16 << 10 // of the file
	machoSegLen    = 72
	machoSectLen   = 80
	machoNlistLen  = 16

	machoSectType     = 0xff
	machoZerofill     = 1
	machoNonLazyPtrs  = 6
	machoLazyPtrs     = 7
	machoModInitFuncs = 9
	machoSectCode     = 0x80000400
	machoSegDwarf     = "__DWARF"
	machoSegLinkedit  = "__LINKEDIT"
)

// zdataMacho returns the executable file with its data compressed.
//
// The segments are cut, at pages, into pieces that are as they were and pieces that
// have no bytes in the file and are writable, for zdataStart to fill: the read-only
// data that follows the code in __TEXT, and all of __DATA_CONST and __DATA but what dyld
// or tools look at (the pointers dyld binds, __go_buildinfo, __go_fipsinfo). dyld's
// tables are written anew, for the new segments, without the rebases of what is
// compressed. The segment __ZDATA has the rest, at the first page at or after runtime.end.
func (ctxt *Link) zdataMacho(file []byte) ([]byte, error) {
	le := binary.LittleEndian
	ldr := ctxt.loader
	if le.Uint32(file) != MH_MAGIC_64 {
		return nil, errors.New("not a 64-bit executable")
	}
	cstr := func(b []byte) string {
		s, _, _ := strings.Cut(string(b), "\x00")
		return s
	}

	// The runtime's zdataFind knows the page.
	page := uint64(4 << 10)
	if ctxt.Arch.Family == sys.ARM64 {
		page = 16 << 10
	}
	if uint64(ctxt.FlagRound) != page {
		return nil, fmt.Errorf("segments are aligned to %#x rather than %#x", ctxt.FlagRound, page)
	}

	// Read the load commands.
	var segs []*zdataSeg
	type loadCmd struct {
		cmd uint32
		b   []byte
	}
	var cmds []loadCmd
	ncmds := int(le.Uint32(file[16:]))
	b := file[32:]
	for i := 0; i < ncmds; i++ {
		cmd, n := le.Uint32(b), le.Uint32(b[4:])
		c := b[:n]
		b = b[n:]
		if cmd != imacho.LC_SEGMENT_64 {
			cmds = append(cmds, loadCmd{cmd, slices.Clone(c)})
			continue
		}
		s := &zdataSeg{
			name:  cstr(c[8:24]),
			vaddr: le.Uint64(c[24:]), vsize: le.Uint64(c[32:]),
			off: le.Uint64(c[40:]), filesize: le.Uint64(c[48:]),
			maxprot: le.Uint32(c[56:]), initprot: le.Uint32(c[60:]),
			flags: le.Uint32(c[68:]),
		}
		for t := c[machoSegLen:]; len(t) >= machoSectLen; t = t[machoSectLen:] {
			x := zdataSect{
				name: cstr(t[:16]), seg: cstr(t[16:32]),
				addr: le.Uint64(t[32:]), size: le.Uint64(t[40:]),
				off: le.Uint32(t[48:]), align: le.Uint32(t[52:]),
				flags: le.Uint32(t[64:]),
				res:   [3]uint32{le.Uint32(t[68:]), le.Uint32(t[72:]), le.Uint32(t[76:])},
			}
			x.isZero = x.flags&machoSectType == machoZerofill
			if typ := x.flags & machoSectType; typ >= 0x10 {
				return nil, fmt.Errorf("unexpected section %s of type %d", x.name, typ)
			}
			s.sects = append(s.sects, x)
		}
		s.data = file[s.off : s.off+s.filesize]
		segs = append(segs, s)
	}

	// Cut the segments.
	var pieces []*zdataSeg
	var dwarf, linkedit *zdataSeg
	var memEnd uint64
	var regions []zdataRegion
	var rodata []zdataRange
	for _, s := range segs {
		switch s.name {
		case "__TEXT", "__DATA_CONST", "__DATA":
		case machoSegDwarf:
			dwarf = s
			continue
		case machoSegLinkedit:
			linkedit = s
			continue
		default:
			if s.filesize != 0 {
				return nil, fmt.Errorf("unexpected segment %s", s.name)
			}
			pieces = append(pieces, s)
			continue
		}
		memEnd = s.vaddr + s.vsize
		// The pages to keep, of those that have something in the file.
		npage := zdataRound(s.filesize, page) / page
		keep := make([]bool, npage)
		mark := func(addr, size uint64) {
			for p := (addr - s.vaddr) / page; p < npage && p*page < addr+size-s.vaddr; p++ {
				keep[p] = true
			}
		}
		if s.name == "__TEXT" {
			mark(s.vaddr, 1) // the headers
		}
		for _, x := range s.sects {
			switch typ := x.flags & machoSectType; {
			case x.flags&machoSectCode != 0,
				typ == machoNonLazyPtrs, typ == machoLazyPtrs, typ == machoModInitFuncs,
				x.name == "__go_buildinfo", x.name == "__go_fipsinfo":
				mark(x.addr, x.size)
			}
		}
		for _, r := range ctxt.machobind {
			if a := uint64(ldr.SymValue(r.sym) + r.off); a >= s.vaddr && a < s.vaddr+s.vsize {
				mark(a, 8)
			}
		}
		for p := uint64(0); p < npage || p == 0; {
			e := p + 1
			for e < npage && keep[e] == keep[p] {
				e++
			}
			x := &zdataSeg{
				name: s.name, vaddr: s.vaddr + p*page, vsize: (e - p) * page,
				maxprot: s.maxprot, initprot: s.initprot, flags: s.flags,
				compress: npage > 0 && !keep[p],
			}
			x.data = s.data[min(p*page, s.filesize):min(e*page, s.filesize)]
			if e >= npage {
				// With what is zero after it.
				x.vsize = s.vsize - p*page
			}
			if x.compress {
				x.vsize = zdataRound(x.vsize, page)
				x.maxprot, x.initprot, x.flags = 3, 3, 0
				regions = append(regions, zdataRegion{x.vaddr, x.data})
				switch s.name {
				case "__DATA":
					x.name = "__DATA_Z"
				case "__DATA_CONST":
					x.name = "__DATA_CONST_Z"
				default:
					x.name = "__RODATA_Z"
				}
				if s.name != "__DATA" {
					rodata = append(rodata, zdataRange{x.vaddr, x.vsize})
				}
				x.data = nil
			}
			pieces = append(pieces, x)
			p = e
		}

		// The sections, cut as the segment is.
		first := len(pieces)
		for first > 0 && pieces[first-1].vaddr >= s.vaddr && pieces[first-1].vsize > 0 {
			first--
		}
		mine := pieces[first:]
		for _, x := range s.sects {
			placed := false
			for i, pc := range mine {
				lo, hi := max(x.addr, pc.vaddr), min(x.addr+x.size, pc.vaddr+pc.vsize)
				if i == len(mine)-1 {
					hi = min(x.addr+x.size, max(hi, lo))
				}
				if lo > hi || lo == hi && (placed || x.size > 0) {
					continue
				}
				y := x
				y.addr, y.size, y.seg = lo, hi-lo, pc.name
				if pc.compress {
					y.flags = y.flags&^machoSectType | machoZerofill
				}
				y.isZero = y.flags&machoSectType == machoZerofill
				pc.sects = append(pc.sects, y)
				placed = true
			}
			if !placed {
				return nil, fmt.Errorf("section %s is not in its segment", x.name)
			}
		}
	}
	if linkedit == nil {
		return nil, errors.New("no __LINKEDIT")
	}
	if len(regions) == 0 {
		return file, errors.New("the program is too small to have data to compress")
	}

	// The rebases of what is compressed, and those and the binds that stay dyld's.
	segOf := func(addr uint64) (int, *zdataSeg) {
		for i, s := range pieces {
			if addr >= s.vaddr && addr < s.vaddr+s.vsize && s.initprot != 0 {
				return i, s
			}
		}
		return 0, nil
	}
	var relocs []uint64
	var kept []machoRebaseRecord
	pie := ctxt.IsPIE() && ctxt.IsInternal()
	for _, r := range ctxt.machorebase {
		addr := uint64(ldr.SymValue(r.sym) + r.off)
		_, s := segOf(addr)
		switch {
		case s == nil:
			return nil, fmt.Errorf("rebase outside the program at %#x", addr)
		case s.compress:
			if addr+8 > s.vaddr+s.vsize {
				return nil, fmt.Errorf("rebase across pages at %#x", addr)
			}
			relocs = append(relocs, addr)
		default:
			if addr+8 > s.vaddr+s.vsize {
				return nil, fmt.Errorf("rebase across pages at %#x", addr)
			}
			kept = append(kept, r)
		}
	}
	slices.Sort(relocs)
	var rebase, bind []byte
	if pie {
		place := func(addr uint64) (uint8, uint64) {
			i, s := segOf(addr)
			return uint8(i), addr - s.vaddr
		}
		rebase = ctxt.machoRebaseTable(kept, place)
		bind = ctxt.machoBindTable(place)
	}

	end := uint64(ldr.SymValue(ldr.Lookup("runtime.end", 0)))
	if end != memEnd {
		return nil, fmt.Errorf("the program ends at %#x, not at runtime.end, %#x", memEnd, end)
	}
	self := zdataRound(end, page)
	if last := pieces[len(pieces)-1]; last.vaddr+last.vsize > self {
		return nil, errors.New("the segments end after the data")
	}
	blob, err := zdataBlob(self, regions, relocs, rodata)
	if err != nil {
		return nil, err
	}
	pieces = append(pieces, func() []*zdataSeg {
		z := &zdataSeg{name: "__ZDATA", vaddr: self, vsize: zdataRound(uint64(len(blob)), zdataMachoPage),
			maxprot: 1, initprot: 1, data: blob}
		if dwarf != nil {
			return []*zdataSeg{dwarf, z}
		}
		return []*zdataSeg{z}
	}()...)

	// Lay the file out.
	var out []byte
	dwarfOff := uint64(0)
	if dwarf != nil {
		dwarfOff = dwarf.off
	}
	for _, s := range pieces {
		s.off, s.filesize = 0, uint64(len(s.data))
		if len(s.data) == 0 {
			continue
		}
		out = append(out, make([]byte, zdataRound(uint64(len(out)), zdataMachoPage)-uint64(len(out)))...)
		s.off = uint64(len(out))
		out = append(out, s.data...)
		if s == dwarf {
			for i := range s.sects {
				x := &s.sects[i]
				x.off = uint32(uint64(x.off) - dwarfOff + s.off)
			}
			continue
		}
		for i := range s.sects {
			if x := &s.sects[i]; !x.isZero {
				x.off = uint32(s.off + x.addr - s.vaddr)
			}
		}
	}
	for _, s := range pieces {
		for i := range s.sects {
			if s.sects[i].isZero {
				s.sects[i].off = 0
			}
		}
	}
	out = append(out, make([]byte, zdataRound(uint64(len(out)), zdataMachoPage)-uint64(len(out)))...)

	// __LINKEDIT.
	linkOff := uint64(len(out))
	var sigCmd []byte
	var symtab []byte // the command
	// What is between the bind table and the signature moves as it is.
	oldLink, oldEnd := linkedit.off, linkedit.off+linkedit.filesize
	oldRest := oldLink
	for _, c := range cmds {
		switch c.cmd {
		case imacho.LC_DYLD_INFO_ONLY:
			oldRest = uint64(le.Uint32(c.b[16:])) + uint64(le.Uint32(c.b[20:]))
		case imacho.LC_SYMTAB:
			symtab = c.b
		case imacho.LC_CODE_SIGNATURE:
			sigCmd = c.b
			oldEnd = uint64(le.Uint32(c.b[8:]))
		}
	}
	out = append(append(out, rebase...), bind...)
	newRest := uint64(len(out))
	out = append(out, file[oldRest:oldEnd]...)
	moved := func(b []byte) {
		if v := le.Uint32(b); v != 0 {
			le.PutUint32(b, uint32(uint64(v)-oldRest+newRest))
		}
	}
	for _, c := range cmds {
		switch c.cmd {
		case imacho.LC_DYLD_INFO_ONLY:
			le.PutUint32(c.b[8:], uint32(linkOff))
			le.PutUint32(c.b[12:], uint32(len(rebase)))
			le.PutUint32(c.b[16:], uint32(linkOff)+uint32(len(rebase)))
			le.PutUint32(c.b[20:], uint32(len(bind)))
		case imacho.LC_SYMTAB:
			moved(c.b[8:])
			moved(c.b[16:])
		case imacho.LC_DYSYMTAB:
			for _, o := range []int{32, 40, 48, 56, 64, 72} {
				moved(c.b[o:])
			}
		}
	}
	// The sections that symbols are in have new numbers.
	if symtab != nil {
		var all []zdataSect
		for _, s := range pieces {
			all = append(all, s.sects...)
		}
		var old []zdataSect // before they were cut
		for _, s := range segs {
			old = append(old, s.sects...)
		}
		off, n := int(le.Uint32(symtab[8:])), int(le.Uint32(symtab[12:]))
		for i := 0; i < n; i++ {
			e := out[off+i*machoNlistLen:]
			if e[5] == 0 {
				continue
			}
			v, was := le.Uint64(e[8:]), old[e[5]-1]
			num := 0
			for j, x := range all {
				// A section that was cut has its name in each piece.
				if x.name == was.name && x.addr >= was.addr && x.addr <= was.addr+was.size && (num == 0 || v >= x.addr) {
					num = j + 1
				}
			}
			if num == 0 || num > math.MaxUint8 {
				return nil, errors.New("a symbol has no section")
			}
			e[5] = uint8(num)
		}
	}
	out = append(out, make([]byte, zdataRound(uint64(len(out)), 16)-uint64(len(out)))...)
	sigOff, sigLen := int64(len(out)), int64(0)
	if sigCmd != nil {
		sigLen = codesign.Size(sigOff, "a.out")
		le.PutUint32(sigCmd[8:], uint32(sigOff))
		le.PutUint32(sigCmd[12:], uint32(sigLen))
	}
	linkedit.vaddr = self + zdataRound(uint64(len(blob)), zdataMachoPage)
	linkedit.off = linkOff
	linkedit.filesize = uint64(sigOff+sigLen) - linkOff
	linkedit.vsize = linkedit.filesize
	pieces = append(pieces, linkedit)

	// The headers.
	hdr := slices.Clone(file[:32])
	name16 := func(s string) []byte { return append([]byte(s), make([]byte, 16-len(s))...) }
	for _, s := range pieces {
		hdr = le.AppendUint32(hdr, imacho.LC_SEGMENT_64)
		hdr = le.AppendUint32(hdr, uint32(machoSegLen+machoSectLen*len(s.sects)))
		hdr = append(hdr, name16(s.name)...)
		for _, v := range []uint64{s.vaddr, s.vsize, s.off, s.filesize} {
			hdr = le.AppendUint64(hdr, v)
		}
		for _, v := range []uint32{s.maxprot, s.initprot, uint32(len(s.sects)), s.flags} {
			hdr = le.AppendUint32(hdr, v)
		}
		for _, x := range s.sects {
			hdr = append(append(hdr, name16(x.name)...), name16(x.seg)...)
			hdr = le.AppendUint64(le.AppendUint64(hdr, x.addr), x.size)
			for _, v := range []uint32{x.off, x.align, 0, 0, x.flags, x.res[0], x.res[1], x.res[2]} {
				hdr = le.AppendUint32(hdr, v)
			}
		}
	}
	for _, c := range cmds {
		hdr = append(hdr, c.b...)
	}
	le.PutUint32(hdr[16:], uint32(len(pieces)+len(cmds)))
	le.PutUint32(hdr[20:], uint32(len(hdr)-32))
	if len(hdr) > int(ctxt.HEADR) {
		return nil, fmt.Errorf("the headers are %d bytes, more than %d", len(hdr), ctxt.HEADR)
	}
	clear(out[:ctxt.HEADR])
	copy(out, hdr)

	if sigCmd != nil {
		var text *zdataSeg
		for _, s := range pieces {
			if s.name == "__TEXT" {
				text = s
				break
			}
		}
		sig := make([]byte, sigLen)
		codesign.Sign(sig, bytes.NewBuffer(slices.Clone(out)), "a.out", sigOff, int64(text.off), int64(text.filesize), ctxt.IsExe() || ctxt.IsPIE())
		out = append(out, sig...)
	}
	return out, nil
}
