// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ld

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

// zdataPE returns the executable file with its data compressed.
//
// .rdata has no bytes in the file and is writable, for zdataStart to fill
// and make read-only. .data has what is at its beginning: .go.buildinfo,
// for tools to find, and the import address table, for the loader to fill.
// .reloc has the relocations of what is in the file. The section .zdata,
// the last, has the rest, and the load configuration, which the
// loader reads from .rdata before the program runs.
func (ctxt *Link) zdataPE(file []byte) ([]byte, error) {
	le := binary.LittleEndian
	f, err := pe.NewFile(bytes.NewReader(file))
	if err != nil {
		return nil, err
	}
	opt, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok {
		return nil, errors.New("not a 64-bit executable")
	}
	const sectLen = 40
	peOff := int(le.Uint32(file[0x3c:]))
	optOff := peOff + 4 + 20
	sectOff := optOff + int(f.FileHeader.SizeOfOptionalHeader)
	nsect := len(f.Sections)
	if sectOff+(nsect+1)*sectLen > int(opt.SizeOfHeaders) {
		return nil, errors.New("no room for a section header")
	}
	align := uint64(opt.FileAlignment)
	inSect := func(s *pe.Section, rva uint32) bool {
		return rva >= s.VirtualAddress && rva < s.VirtualAddress+s.VirtualSize
	}

	var rdata, data, reloc *pe.Section
	for _, s := range f.Sections {
		switch s.Name {
		case ".rdata":
			rdata = s
		case ".data":
			data = s
		case ".reloc":
			reloc = s
		}
	}
	if rdata == nil || data == nil {
		return nil, errors.New("no .rdata or .data")
	}

	// What of .data to keep.
	keep := uint64(0)
	dir := opt.DataDirectory
	keepTo := func(rva uint64) { keep = max(keep, rva-uint64(data.VirtualAddress)) }
	for _, s := range ctxt.Segdata.Sections {
		if s.Name == ".go.buildinfo" || s.Name == ".go.fipsinfo" {
			keepTo(s.Vaddr + s.Length - uint64(ctxt.PEBASE))
		}
	}
	for i, d := range dir {
		if d.Size == 0 || i == pe.IMAGE_DIRECTORY_ENTRY_LOAD_CONFIG {
			continue
		}
		switch {
		case inSect(rdata, d.VirtualAddress):
			return nil, fmt.Errorf("unexpected directory %d in .rdata", i)
		case inSect(data, d.VirtualAddress):
			if i != pe.IMAGE_DIRECTORY_ENTRY_IAT {
				return nil, fmt.Errorf("unexpected directory %d in .data", i)
			}
			keepTo(uint64(d.VirtualAddress) + uint64(d.Size))
		}
	}
	keep = min(zdataRound(keep, align), uint64(data.Size))

	raw := func(s *pe.Section) []byte { return file[s.Offset : s.Offset+min(s.Size, s.VirtualSize)] }
	compressed := func(rva uint32) bool {
		return inSect(rdata, rva) || inSect(data, rva) && uint64(rva-data.VirtualAddress) >= keep
	}
	base := opt.ImageBase
	regions := []zdataRegion{{base + uint64(rdata.VirtualAddress), raw(rdata)}}
	if d := raw(data); uint64(len(d)) > keep {
		regions = append(regions, zdataRegion{base + uint64(data.VirtualAddress) + keep, d[keep:]})
	}

	// The relocations.
	var relocs []uint64
	var newReloc []byte
	if d := dir[pe.IMAGE_DIRECTORY_ENTRY_BASERELOC]; d.Size != 0 {
		if reloc == nil || d.VirtualAddress != reloc.VirtualAddress {
			return nil, errors.New("unexpected place of the relocations")
		}
		for t := raw(reloc)[:d.Size]; len(t) >= 8; {
			page, n := le.Uint32(t), le.Uint32(t[4:])
			if n < 8 || int(n) > len(t) {
				return nil, errors.New("bad relocations")
			}
			var kept []byte
			for e := t[8:n]; len(e) >= 2; e = e[2:] {
				v := le.Uint16(e)
				if v>>12 == 0 { // padding
					continue
				}
				rva := page + uint32(v&0xfff)
				if !compressed(rva) {
					kept = append(kept, e[:2]...)
					continue
				}
				if v>>12 != IMAGE_REL_BASED_DIR64 {
					return nil, fmt.Errorf("unexpected relocation type %d", v>>12)
				}
				relocs = append(relocs, base+uint64(rva))
			}
			t = t[n:]
			if len(kept) > 0 {
				if len(kept)&3 != 0 {
					kept = append(kept, 0, 0)
				}
				newReloc = le.AppendUint32(newReloc, page)
				newReloc = le.AppendUint32(newReloc, uint32(8+len(kept)))
				newReloc = append(newReloc, kept...)
			}
		}
		slices.Sort(relocs)
	}

	// The new section.
	zva := uint64(opt.SizeOfImage)
	blob, err := zdataBlob(base+zva, regions, relocs, []zdataRange{{base + uint64(rdata.VirtualAddress), uint64(rdata.VirtualSize)}})
	if err != nil {
		return nil, err
	}
	lcRVA := uint32(0)
	if d := dir[pe.IMAGE_DIRECTORY_ENTRY_LOAD_CONFIG]; d.Size != 0 && inSect(rdata, d.VirtualAddress) {
		start := base + uint64(d.VirtualAddress)
		if i, _ := slices.BinarySearch(relocs, start-7); i < len(relocs) && relocs[i] < start+uint64(d.Size) {
			return nil, errors.New("unexpected relocation of the load configuration")
		}
		for len(blob)&15 != 0 {
			blob = append(blob, 0)
		}
		lcRVA = uint32(zva) + uint32(len(blob))
		off := d.VirtualAddress - rdata.VirtualAddress
		blob = append(blob, raw(rdata)[off:off+d.Size]...)
	}

	// Lay the file out.
	out := append([]byte(nil), file[:opt.SizeOfHeaders]...)
	write := func(hdr []byte, b []byte) {
		le.PutUint32(hdr[16:], uint32(zdataRound(uint64(len(b)), align)))
		if len(b) == 0 {
			le.PutUint32(hdr[20:], 0)
			return
		}
		le.PutUint32(hdr[20:], uint32(len(out)))
		out = append(out, b...)
		out = append(out, make([]byte, zdataRound(uint64(len(out)), align)-uint64(len(out)))...)
	}
	for i, s := range f.Sections {
		var hdr [sectLen]byte
		copy(hdr[:], file[sectOff+i*sectLen:])
		b := file[s.Offset : s.Offset+s.Size]
		switch s {
		case rdata:
			b = nil
			le.PutUint32(hdr[36:], IMAGE_SCN_CNT_UNINITIALIZED_DATA|IMAGE_SCN_MEM_READ|IMAGE_SCN_MEM_WRITE)
		case data:
			b = b[:keep]
		case reloc:
			// It stays as long in memory: sections are contiguous.
			b = newReloc
			le.PutUint32(out[optOff+112+8*pe.IMAGE_DIRECTORY_ENTRY_BASERELOC+4:], uint32(len(newReloc)))
			if len(newReloc) == 0 {
				le.PutUint32(out[optOff+112+8*pe.IMAGE_DIRECTORY_ENTRY_BASERELOC:], 0)
			}
		}
		if p := f.FileHeader.PointerToSymbolTable; p != 0 && len(b) > 0 && p >= s.Offset && p < s.Offset+s.Size {
			le.PutUint32(out[peOff+4+8:], uint32(len(out))+p-s.Offset)
		}
		write(hdr[:], b)
		copy(out[sectOff+i*sectLen:], hdr[:])
	}
	var hdr [sectLen]byte
	copy(hdr[:], ".zdata")
	le.PutUint32(hdr[8:], uint32(len(blob)))
	le.PutUint32(hdr[12:], uint32(zva))
	le.PutUint32(hdr[36:], IMAGE_SCN_CNT_INITIALIZED_DATA|IMAGE_SCN_MEM_READ)
	write(hdr[:], blob)
	copy(out[sectOff+nsect*sectLen:], hdr[:])

	le.PutUint16(out[peOff+4+2:], uint16(nsect+1))
	le.PutUint32(out[optOff+56:], uint32(zva+zdataRound(uint64(len(blob)), uint64(opt.SectionAlignment))))
	if lcRVA != 0 {
		le.PutUint32(out[optOff+112+8*pe.IMAGE_DIRECTORY_ENTRY_LOAD_CONFIG:], lcRVA)
	}
	if uint64(len(out)) > 1<<32-1 {
		return nil, errors.New("file too large")
	}
	return out, nil
}
