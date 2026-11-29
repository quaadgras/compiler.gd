// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && amd64

package runtime

import "unsafe"

// A program with cgo is linked with a libc, whose dynamic loader
// started it: its dlopen, dlsym, dlclose and dlerror are the program's
// (cdl.go is for a program with none). They are found as a debugger
// finds them, with no C of the runtime's: the program's dynamic section
// (by AT_PHDR) has DT_DEBUG, which the loader set to its r_debug, whose
// list of the objects that it loaded has each one's dynamic section,
// with the symbols that it defines. A function of a library that this
// dlopen loads runs on the thread pointer that the M has, its libc's.

// cdlSystem finds the dl functions of the program's libc, and reports
// whether it found them.
func cdlSystem() bool {
	var phdr, phnum uintptr
	for j := 0; j+1 < len(auxv); j += 2 {
		switch auxv[j] {
		case 3: // AT_PHDR
			phdr = auxv[j+1]
		case 5: // AT_PHNUM
			phnum = auxv[j+1]
		}
	}
	if phdr == 0 {
		return false
	}
	var bias, dyn uintptr
	for i := uintptr(0); i < phnum; i++ {
		p := (*cdlPhdr)(unsafe.Pointer(phdr + i*unsafe.Sizeof(cdlPhdr{})))
		if p.typ == 6 { // PT_PHDR
			bias = phdr - uintptr(p.vaddr)
		}
	}
	for i := uintptr(0); i < phnum; i++ {
		p := (*cdlPhdr)(unsafe.Pointer(phdr + i*unsafe.Sizeof(cdlPhdr{})))
		if p.typ == 2 { // PT_DYNAMIC
			dyn = bias + uintptr(p.vaddr)
		}
	}
	if dyn == 0 {
		return false
	}
	var rdebug uintptr
	for d := dyn; ; d += 16 {
		tag, val := *(*int64)(unsafe.Pointer(d)), *(*uintptr)(unsafe.Pointer(d + 8))
		if tag == 0 {
			break
		}
		if tag == 21 { // DT_DEBUG
			rdebug = val
		}
	}
	if rdebug == 0 {
		return false
	}
	names := [4]string{"dlopen", "dlsym", "dlclose", "dlerror"}
	var found [4]uintptr
	// struct r_debug { int r_version; struct link_map *r_map; ... }
	// struct link_map { l_addr, l_name, l_ld, l_next, l_prev }
	for lm := *(*uintptr)(unsafe.Pointer(rdebug + 8)); lm != 0; lm = *(*uintptr)(unsafe.Pointer(lm + 24)) {
		base, ld := *(*uintptr)(unsafe.Pointer(lm)), *(*uintptr)(unsafe.Pointer(lm + 16))
		for k, name := range names {
			if found[k] == 0 {
				found[k] = cdlLookup(base, ld, name)
			}
		}
	}
	for _, f := range found {
		if f == 0 {
			return false
		}
	}
	cdl.dlopen, cdl.dlsym, cdl.dlclose, cdl.dlerror = found[0], found[1], found[2], found[3]
	cdlProgname(rdebug)
	return true
}

// cdlProgname gives musl's names of the program (program_invocation_name
// and program_invocation_short_name, which libraries look at: Mesa's
// driver configuration takes the program's name from them) argv[0], if
// they are nil: a program that Go's linker linked starts at Go's entry,
// and musl's __libc_start_main, which sets them, never runs.
func cdlProgname(rdebug uintptr) {
	if argc < 1 {
		return
	}
	full := argv_index(argv, 0)
	short := full
	for p := full; *p != 0; p = add1(p) {
		if *p == '/' {
			short = add1(p)
		}
	}
	for lm := *(*uintptr)(unsafe.Pointer(rdebug + 8)); lm != 0; lm = *(*uintptr)(unsafe.Pointer(lm + 24)) {
		base, ld := *(*uintptr)(unsafe.Pointer(lm)), *(*uintptr)(unsafe.Pointer(lm + 16))
		f, s := cdlSym(base, ld, "__progname_full", 1), cdlSym(base, ld, "__progname", 1)
		if f == 0 || s == 0 {
			continue
		}
		if *(**byte)(unsafe.Pointer(f)) == nil {
			*(**byte)(unsafe.Pointer(f)) = full
		}
		if *(**byte)(unsafe.Pointer(s)) == nil {
			*(**byte)(unsafe.Pointer(s)) = short
		}
		return
	}
}

// cdlLookup returns the address of the function name that the object
// loaded at base, whose dynamic section is ld, defines, or 0.
func cdlLookup(base, ld uintptr, name string) uintptr { return cdlSym(base, ld, name, 2) }

// cdlSym returns the address of the symbol name, of ELF type stt
// (STT_FUNC 2, STT_OBJECT 1), that the object defines, or 0.
func cdlSym(base, ld uintptr, name string, stt uint8) uintptr {
	if ld == 0 {
		return 0
	}
	var symtab, strtab, hash, gnuhash uintptr
	for d := ld; ; d += 16 {
		tag, val := *(*int64)(unsafe.Pointer(d)), *(*uintptr)(unsafe.Pointer(d + 8))
		if tag == 0 {
			break
		}
		// glibc's loader makes the addresses absolute, musl's leaves
		// them relative to the base.
		if val < base {
			val += base
		}
		switch tag {
		case 4: // DT_HASH
			hash = val
		case 5: // DT_STRTAB
			strtab = val
		case 6: // DT_SYMTAB
			symtab = val
		case 0x6ffffef5: // DT_GNU_HASH
			gnuhash = val
		}
	}
	if symtab == 0 || strtab == 0 {
		return 0
	}
	u32 := func(a uintptr) uint32 { return *(*uint32)(unsafe.Pointer(a)) }
	match := func(i uint32) uintptr {
		s := symtab + uintptr(i)*24 // Elf64_Sym
		shndx, value := *(*uint16)(unsafe.Pointer(s + 6)), *(*uintptr)(unsafe.Pointer(s + 8))
		if shndx == 0 || value == 0 || *(*uint8)(unsafe.Pointer(s + 4))&0xf != stt {
			return 0
		}
		p := strtab + uintptr(u32(s))
		for j := 0; j < len(name); j++ {
			if *(*byte)(unsafe.Pointer(p + uintptr(j))) != name[j] {
				return 0
			}
		}
		if *(*byte)(unsafe.Pointer(p + uintptr(len(name)))) != 0 {
			return 0
		}
		return base + value
	}
	switch {
	case gnuhash != 0:
		h := uint32(5381)
		for j := 0; j < len(name); j++ {
			h = h*33 + uint32(name[j])
		}
		nbuckets, symoffset, bloomSize := u32(gnuhash), u32(gnuhash+4), u32(gnuhash+8)
		buckets := gnuhash + 16 + uintptr(bloomSize)*8
		chain := buckets + uintptr(nbuckets)*4
		if nbuckets == 0 {
			return 0
		}
		i := u32(buckets + uintptr(h%nbuckets)*4)
		if i < symoffset {
			return 0
		}
		for ; ; i++ {
			c := u32(chain + uintptr(i-symoffset)*4)
			if c|1 == h|1 {
				if a := match(i); a != 0 {
					return a
				}
			}
			if c&1 != 0 {
				return 0
			}
		}
	case hash != 0:
		h := uint32(0)
		for j := 0; j < len(name); j++ {
			h = h<<4 + uint32(name[j])
			g := h & 0xf0000000
			h ^= g >> 24
			h &^= g
		}
		nbucket := u32(hash)
		if nbucket == 0 {
			return 0
		}
		chain := hash + 8 + uintptr(nbucket)*4
		for i := u32(hash + 8 + uintptr(h%nbucket)*4); i != 0; i = u32(chain + uintptr(i)*4) {
			if a := match(i); a != 0 {
				return a
			}
		}
	}
	return 0
}
