// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ld

import (
	"bytes"
	"cmd/link/internal/zdata"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"runtime"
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
	end := uint64(ctxt.loader.SymValue(ctxt.loader.Lookup("runtime.end", 0)))
	out, err := zdataELF(old, end)
	if err != nil {
		Exitf("-zdata: %v", err)
	}
	// What is written has the mode of what the linker wrote.
	if err := os.WriteFile(name, out, 0o777); err != nil {
		Exitf("-zdata: %v", err)
	}
	if ctxt.Debugvlog != 0 {
		ctxt.Logf("zdata: %d bytes of %d\n", len(out), len(old))
	}
}

const (
	zdataMagic  = 0x31617461647a6467 // "gdzdata1"
	zdataAlign  = 64 << 10
	zdataHdrLen = 32
	elfEhdrLen  = 64
	elfPhdrLen  = 56
	elfShdrLen  = 64
)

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

	type chunk struct {
		dst  uint64
		data []byte
		comp []byte
	}
	var chunks []*chunk
	type addrRange struct{ addr, len uint64 }
	var rodata []addrRange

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
			rodata = append(rodata, addrRange{ph.Vaddr, (ph.Memsz + ph.Align - 1) &^ (ph.Align - 1)})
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
		data := file[ph.Off+keep : ph.Off+ph.Filesz]
		for dst := ph.Vaddr + keep; len(data) > 0; {
			n := min(len(data), zdata.ChunkSize)
			chunks = append(chunks, &chunk{dst: dst, data: data[:n]})
			dst += uint64(n)
			data = data[n:]
		}
	}
	round := func(x, align uint64) uint64 { return (x + align - 1) &^ (align - 1) }
	addr := round(end, zdataAlign)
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

	// Compress.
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

	// The segment. See the runtime's zdataHeader.
	var blob, body []byte
	base := uint64(zdataHdrLen + 32*len(chunks) + 16*len(rodata))
	for _, c := range chunks {
		blob = le.AppendUint64(blob, c.dst)
		blob = le.AppendUint64(blob, uint64(len(c.data)))
		blob = le.AppendUint64(blob, base+uint64(len(body)))
		blob = le.AppendUint64(blob, uint64(len(c.comp)))
		body = append(body, c.comp...)
	}
	for _, r := range rodata {
		blob = le.AppendUint64(blob, r.addr)
		blob = le.AppendUint64(blob, r.len)
	}
	size := base + uint64(len(body))
	var hdr []byte
	hdr = le.AppendUint64(hdr, zdataMagic)
	hdr = le.AppendUint64(hdr, size)
	hdr = le.AppendUint64(hdr, uint64(len(chunks)))
	hdr = le.AppendUint64(hdr, uint64(len(rodata)))
	blob = append(append(hdr, blob...), body...)

	// Lay the file out: the text segment, the beginnings of the
	// others, the new segment, and what is not loaded.
	out := append([]byte(nil), file[:text]...)
	pad := func(align uint64) {
		out = append(out, make([]byte, round(uint64(len(out)), align)-uint64(len(out)))...)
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
			newOff[i] = round(newOff[i], p.Align)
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
