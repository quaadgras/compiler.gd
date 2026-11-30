// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ld

import (
	"bytes"
	"cmd/internal/objabi"
	"cmd/internal/sys"
	"cmd/link/internal/zdata"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"
)

// zdata compresses the data of the executable that was written.
// See doc/gd/compressed-data.md.
func (ctxt *Link) zdata() {
	name := ctxt.flagOutfile
	old, err := os.ReadFile(name)
	if err != nil {
		Exitf("-zdata: %v", err)
	}
	var out []byte
	switch ctxt.HeadType {
	case objabi.Hwindows:
		out, err = ctxt.zdataPE(old)
	case objabi.Hdarwin:
		out, err = ctxt.zdataMacho(old)
	default:
		end := uint64(ctxt.loader.SymValue(ctxt.loader.Lookup("runtime.end", 0)))
		out, err = zdataELF(old, end)
	}
	if err != nil {
		Exitf("-zdata: %v", err)
	}
	// What is written has the mode of what the linker wrote. It is
	// not the same file: macOS remembers the signature of one.
	fi, err := os.Stat(name)
	if err == nil {
		err = os.Remove(name)
	}
	if err == nil {
		err = os.WriteFile(name, out, fi.Mode().Perm())
	}
	if err != nil {
		Exitf("-zdata: %v", err)
	}
	if ctxt.Debugvlog != 0 {
		ctxt.Logf("zdata: %d bytes of %d\n", len(out), len(old))
	}
}

// zdataSupported reports whether the target's runtime has zdataStart.
func (ctxt *Link) zdataSupported() bool {
	if ctxt.portablePE || ctxt.portableMachO {
		return false
	}
	switch ctxt.HeadType {
	case objabi.Hlinux, objabi.Hdarwin:
		return ctxt.Arch.Family == sys.AMD64 || ctxt.Arch.Family == sys.ARM64
	case objabi.Hwindows:
		return ctxt.Arch.Family == sys.AMD64
	}
	return false
}

const (
	zdataMagic    = 0x31617461647a6467 // "gdzdata1"
	zdataAlign    = 64 << 10
	zdataHdrLen   = 48
	zdataChunkLen = 48
	zdataRangeLen = 16
	elfEhdrLen    = 64
	elfPhdrLen    = 56
	elfShdrLen    = 64
)

// A zdataRegion is data to compress, and its address.
type zdataRegion struct {
	addr uint64
	data []byte
}

// A zdataRange is memory to make read-only.
type zdataRange struct{ addr, len uint64 }

func zdataRound(x, align uint64) uint64 { return (x + align - 1) &^ (align - 1) }

// zdataBlob makes the contents of the segment to add to a program, at the address
// self. See the runtime's zdataHeader. relocs are the addresses of the pointers in
// the regions that move with the program, in order.
func zdataBlob(self uint64, regions []zdataRegion, relocs []uint64, rodata []zdataRange) ([]byte, error) {
	le := binary.LittleEndian
	type chunk struct {
		dst    uint64
		data   []byte
		comp   []byte
		reloc  []byte
		nreloc int
	}
	var chunks []*chunk
	for _, r := range regions {
		addr, data := r.addr, r.data
		for len(data) > 0 {
			n := min(len(data), zdata.ChunkSize)
			// The threads do not share pointers.
			for n < len(data) {
				i := sort.Search(len(relocs), func(i int) bool { return relocs[i]+8 > addr+uint64(n) })
				if i == len(relocs) || relocs[i] >= addr+uint64(n) {
					break
				}
				n = int(relocs[i] - addr)
			}
			c := &chunk{dst: addr, data: data[:n]}
			chunks = append(chunks, c)
			addr += uint64(n)
			data = data[n:]
			prev := c.dst
			for len(relocs) > 0 && relocs[0] < addr {
				if relocs[0] < prev || relocs[0]+8 > addr {
					return nil, fmt.Errorf("unexpected relocation at %#x", relocs[0])
				}
				d := relocs[0] - prev
				prev = relocs[0]
				if d&7 == 0 {
					d >>= 2
				} else {
					d = d<<1 | 1
				}
				c.reloc = binary.AppendUvarint(c.reloc, d)
				c.nreloc++
				relocs = relocs[1:]
			}
		}
	}
	if len(relocs) > 0 {
		return nil, fmt.Errorf("unexpected relocation at %#x", relocs[0])
	}

	var wg sync.WaitGroup
	sem := make(chan bool, runtime.GOMAXPROCS(0))
	bad := make([]bool, len(chunks))
	for i, c := range chunks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- true
			defer func() { <-sem }()
			c.comp = zdata.Compress(c.data)
			if len(c.comp) > len(c.data)/8*7 {
				// Not worth the time.
				c.comp = c.data
				return
			}
			check := make([]byte, len(c.data))
			bad[i] = !zdata.Decompress(check, c.comp) || !bytes.Equal(check, c.data)
		}()
	}
	wg.Wait()
	for _, b := range bad {
		if b {
			return nil, errors.New("internal error: the data does not decompress to what it was")
		}
	}

	var table, body []byte
	base := uint64(zdataHdrLen + zdataChunkLen*len(chunks) + zdataRangeLen*len(rodata))
	for _, c := range chunks {
		src := base + uint64(len(body))
		body = append(body, c.comp...)
		reloc := base + uint64(len(body))
		body = append(body, c.reloc...)
		for _, v := range []uint64{c.dst, uint64(len(c.data)), src, uint64(len(c.comp)), reloc, uint64(c.nreloc)} {
			table = le.AppendUint64(table, v)
		}
	}
	for _, r := range rodata {
		table = le.AppendUint64(table, r.addr)
		table = le.AppendUint64(table, r.len)
	}
	var blob []byte
	for _, v := range []uint64{zdataMagic, self, base + uint64(len(body)), uint64(len(chunks)), uint64(len(rodata)), 0} {
		blob = le.AppendUint64(blob, v)
	}
	return append(append(blob, table...), body...), nil
}

// zdataELF returns the executable file with its data compressed.
// The text segment is as it was. The read-only segment is all zero and
// writable, for zdataStart to fill and make read-only, and so is the
// writable one but for its beginning, where .go.buildinfo and .go.fipsinfo
// are for tools to find. A segment that follows them, at the address after end that
// zdataStart computes, has what they had.
func zdataELF(file []byte, end uint64) ([]byte, error) {
	le := binary.LittleEndian
	f, err := elf.NewFile(bytes.NewReader(file))
	if err != nil {
		return nil, err
	}
	if f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || f.Type != elf.ET_EXEC {
		return nil, errors.New("not a static executable of a fixed address")
	}
	phoff, shoff := le.Uint64(file[0x20:]), le.Uint64(file[0x28:])
	phnum, shnum := len(f.Progs), int(le.Uint16(file[0x3c:]))
	if phoff != elfEhdrLen || int(le.Uint16(file[0x38:])) != phnum {
		return nil, errors.New("unexpected program headers")
	}

	var regions []zdataRegion
	var rodata []zdataRange

	progs := make([]elf.ProgHeader, phnum)
	var text, loadEnd, memEnd uint64 // loadEnd is of the file, memEnd of memory
	for i, p := range f.Progs {
		ph := p.ProgHeader
		progs[i] = ph
		switch ph.Type {
		case elf.PT_INTERP, elf.PT_DYNAMIC, elf.PT_GNU_RELRO:
			return nil, fmt.Errorf("the executable has a %v, as dynamically linked ones do", ph.Type)
		case elf.PT_TLS:
			if ph.Filesz > 0 {
				return nil, errors.New("the executable has thread-local data")
			}
		}
		if ph.Type != elf.PT_LOAD {
			continue
		}
		if ph.Vaddr < memEnd {
			return nil, errors.New("segments out of order")
		}
		loadEnd = max(loadEnd, ph.Off+ph.Filesz)
		memEnd = ph.Vaddr + ph.Memsz
		if ph.Flags&elf.PF_X != 0 {
			if text != 0 || ph.Off != 0 {
				return nil, errors.New("unexpected text segment")
			}
			text = ph.Filesz
			continue
		}
		keep := uint64(0) // what stays in the file
		if ph.Flags&elf.PF_W == 0 {
			rodata = append(rodata, zdataRange{ph.Vaddr, zdataRound(ph.Memsz, ph.Align)})
			progs[i].Flags |= elf.PF_W
		}
		for _, s := range f.Sections {
			if (s.Name == ".go.buildinfo" || s.Name == ".go.fipsinfo") && s.Addr >= ph.Vaddr && s.Addr < ph.Vaddr+ph.Filesz {
				if ph.Flags&elf.PF_W == 0 {
					return nil, errors.New("unexpected read-only " + s.Name)
				}
				keep = max(keep, s.Addr+s.Size-ph.Vaddr)
			}
		}
		progs[i].Filesz = keep
		if data := file[ph.Off+keep : ph.Off+ph.Filesz]; len(data) > 0 {
			regions = append(regions, zdataRegion{ph.Vaddr + keep, data})
		}
	}
	addr := zdataRound(end, zdataAlign)
	if text == 0 || memEnd != end {
		return nil, fmt.Errorf("the program ends at %#x, not at runtime.end, %#x", memEnd, end)
	}
	phdrs := uint64(elfEhdrLen + (phnum+1)*elfPhdrLen)
	for _, s := range f.Sections {
		// The section headers move, for the program headers to grow.
		if s.Type != elf.SHT_NULL && s.Type != elf.SHT_NOBITS && s.Offset < phdrs {
			return nil, errors.New("no room for a program header")
		}
	}
	if phdrs > text {
		return nil, errors.New("no room for a program header")
	}

	blob, err := zdataBlob(addr, regions, nil, rodata)
	if err != nil {
		return nil, err
	}
	size := uint64(len(blob))

	// Lay the file out: the text segment, the beginnings of the
	// others, the new segment, and what is not loaded.
	out := append([]byte(nil), file[:text]...)
	pad := func(align uint64) {
		out = append(out, make([]byte, zdataRound(uint64(len(out)), align)-uint64(len(out)))...)
	}
	newOff := make([]uint64, phnum)
	for i, p := range f.Progs {
		if p.Type != elf.PT_LOAD || p.Flags&elf.PF_X != 0 {
			newOff[i] = p.Off
			continue
		}
		if progs[i].Filesz > 0 {
			pad(p.Align)
		}
		newOff[i] = uint64(len(out))
		if progs[i].Filesz == 0 {
			// The kernel may check that they agree.
			newOff[i] = zdataRound(newOff[i], p.Align)
		}
		if (p.Vaddr-newOff[i])%p.Align != 0 {
			return nil, errors.New("unaligned segment")
		}
		out = append(out, file[p.Off:p.Off+progs[i].Filesz]...)
		progs[i].Off = newOff[i]
	}
	pad(zdataAlign)
	progs = append(progs, elf.ProgHeader{
		Type: elf.PT_LOAD, Flags: elf.PF_R, Off: uint64(len(out)),
		Vaddr: addr, Paddr: addr, Filesz: size, Memsz: size, Align: zdataAlign,
	})
	out = append(out, blob...)
	pad(elf64Align)
	restOff := uint64(len(out))
	out = append(out, file[loadEnd:]...)
	pad(elf64Align)

	// The section headers.
	newShoff := uint64(len(out))
	for i := 0; i < shnum; i++ {
		sh := append([]byte(nil), file[shoff+uint64(i)*elfShdrLen:][:elfShdrLen]...)
		typ, saddr, off, ssize := elf.SectionType(le.Uint32(sh[4:])), le.Uint64(sh[16:]), le.Uint64(sh[24:]), le.Uint64(sh[32:])
		switch {
		case typ == elf.SHT_NULL:
		case off >= loadEnd && typ != elf.SHT_NOBITS:
			le.PutUint64(sh[24:], off-loadEnd+restOff)
		case saddr != 0:
			for j, p := range f.Progs {
				if p.Type != elf.PT_LOAD || saddr < p.Vaddr || saddr >= p.Vaddr+p.Memsz || p.Flags&elf.PF_X != 0 {
					continue
				}
				le.PutUint64(sh[24:], newOff[j]+saddr-p.Vaddr)
				if saddr+ssize > p.Vaddr+progs[j].Filesz {
					// Its data is not in the file any more.
					le.PutUint32(sh[4:], uint32(elf.SHT_NOBITS))
				}
			}
		}
		out = append(out, sh...)
	}

	// The headers.
	if e := shoff + uint64(shnum)*elfShdrLen; e <= text {
		clear(out[shoff:e])
	}
	clear(out[elfEhdrLen:phdrs])
	for i, p := range progs {
		if p.Type == elf.PT_PHDR {
			p.Filesz += elfPhdrLen
			p.Memsz += elfPhdrLen
		}
		ph := out[elfEhdrLen+i*elfPhdrLen:]
		le.PutUint32(ph[0:], uint32(p.Type))
		le.PutUint32(ph[4:], uint32(p.Flags))
		le.PutUint64(ph[8:], p.Off)
		le.PutUint64(ph[16:], p.Vaddr)
		le.PutUint64(ph[24:], p.Paddr)
		le.PutUint64(ph[32:], p.Filesz)
		le.PutUint64(ph[40:], p.Memsz)
		le.PutUint64(ph[48:], p.Align)
	}
	le.PutUint64(out[0x28:], newShoff)
	le.PutUint16(out[0x38:], uint16(len(progs)))
	return out, nil
}

const elf64Align = 8
