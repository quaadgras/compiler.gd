// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package thasm

import (
	"fmt"
	"math/bits"
	"os"
	"strings"
)

// norm is the gadget of a fixed set for a straight-line instruction: one
// that depends on the instruction's registers but not on its immediate,
// which is the gadget's operand (in x17; x16 is free for the gadget). ok is
// false for an instruction that has no immediate to take out, or that names
// a register of the engine's: those are gadgets of their own encoding.
func norm(enc uint32) (body string, operand uint64, ok bool) {
	sf := enc>>31 == 1
	rd, rn, rm, rt2 := int(enc&31), int(enc>>5&31), int(enc>>16&31), int(enc>>10&31)
	engine := func(regs ...int) bool {
		for _, r := range regs {
			if _, is := reserved[r]; is {
				return true
			}
		}
		return false
	}
	// A general register by its number, where 31 is the stack pointer (sp)
	// or zero, in 64 or 32 bits.
	reg := func(n int, sp, x bool) string {
		w := "w"
		if x {
			w = "x"
		}
		if n == 31 {
			if sp {
				if x {
					return "sp"
				}
				return "wsp"
			}
			return w + "zr"
		}
		return fmt.Sprintf("%s%d", w, n)
	}
	x17 := func(x bool) string {
		if x {
			return "x17"
		}
		return "w17"
	}

	// THASM_KEEP lists classes that keep their immediates (for trials).
	keep := func(class string) bool { return strings.Contains(","+os.Getenv("THASM_KEEP")+",", ","+class+",") }
	switch {
	case keep("addsub") && enc&0x1F800000 == 0x11000000,
		keep("logic") && enc&0x1F800000 == 0x12000000,
		keep("mov") && enc&0x1F800000 == 0x12800000,
		keep("mem") && (enc&0x3B000000 == 0x39000000 || enc&0x3B200000 == 0x38000000),
		keep("pair") && enc&0x3A000000 == 0x28000000,
		keep("shift") && enc&0x1F800000 == 0x13000000,
		keep("shreg") && (enc&0x1F000000 == 0x0A000000 || enc&0x1F200000 == 0x0B000000):
		return
	case enc&0x1F800000 == 0x11000000: // add, sub (immediate)
		imm := uint64(enc >> 10 & 0xFFF)
		if enc>>22&1 == 1 {
			imm <<= 12
		}
		if small, _, _, _, _, _ := memSmall(enc); small || imm == 0 || engine(rd, rn) {
			return // (what the stack pointer moves by stays in the gadget)
		}
		op := [...]string{"add", "adds", "sub", "subs"}[enc>>29&3]
		flags := enc>>29&1 == 1
		return fmt.Sprintf("\t%s %s, %s, %s\n", op, reg(rd, !flags, sf), reg(rn, true, sf), x17(sf)), imm, true

	case enc&0x1F800000 == 0x12000000: // and, orr, eor, ands (immediate)
		imm, valid := bitmask(enc>>22&1, enc>>16&63, enc>>10&63, sf)
		opc := enc >> 29 & 3
		if !valid || engine(rd, rn) || rd == 31 && opc != 3 {
			return
		}
		if opc == 1 && rn == 31 {
			return fmt.Sprintf("\tmov x%d, x17\n", rd), imm, true
		}
		op := [...]string{"and", "orr", "eor", "ands"}[opc]
		return fmt.Sprintf("\t%s %s, %s, %s\n", op, reg(rd, false, sf), reg(rn, false, sf), x17(sf)), imm, true

	case enc&0x1F800000 == 0x12800000: // movn, movz, movk
		opc, shift := enc>>29&3, enc>>21&3*16
		imm := uint64(enc >> 5 & 0xFFFF)
		if opc == 1 || engine(rd) || rd == 31 || !sf && shift >= 32 {
			return
		}
		if opc == 3 {
			return fmt.Sprintf("\tbfi %s, %s, #%d, #16\n", reg(rd, false, sf), x17(sf), shift), imm, true
		}
		imm <<= shift
		if opc == 0 {
			imm = ^imm
		}
		if !sf {
			imm &= 0xFFFFFFFF
		}
		return fmt.Sprintf("\tmov x%d, x17\n", rd), imm, true

	case enc&0x3B000000 == 0x39000000, // load, store (unsigned offset)
		enc&0x3B200000 == 0x38000000: // load, store (unscaled offset, or the base moved after or before)
		size, vector, opc := enc>>30, enc>>26&1 == 1, enc>>22&3
		if engine(rn) || !vector && engine(rd) {
			return
		}
		var op, rt string
		switch {
		case vector && opc < 2:
			rt = fmt.Sprintf("%c%d", "bhsd"[size], rd)
		case vector && size == 0:
			rt = fmt.Sprintf("q%d", rd)
		case vector:
			return
		case opc < 2:
			op, rt = [...]string{"b", "h", "", ""}[size], reg(rd, false, size == 3)
		case size == 3:
			return "", 0, true // a prefetch: nothing
		case opc == 2:
			op, rt = [...]string{"sb", "sh", "sw"}[size], reg(rd, false, true)
		case size < 2:
			op, rt = [...]string{"sb", "sh"}[size], reg(rd, false, false)
		default:
			return
		}
		if vector && opc >= 2 {
			opc -= 2
			size = 4
		}
		op = [...]string{"str", "ldr"}[min(opc, 1)] + op
		base := reg(rn, true, true)
		if small, _, _, _, count, _ := memSmall(enc); small && (!vector || rn == 31 || enc>>10&0xFFF < uint32(count)/2) {
			return // (the offset stays in the gadget)
		}
		if enc>>24&1 == 1 {
			return fmt.Sprintf("\t%s %s, [%s, x17]\n", op, rt, base), uint64(enc>>10&0xFFF) << size, true
		}
		imm := uint64(sext(enc>>12&0x1FF, 9))
		switch enc >> 10 & 3 {
		case 0:
			return fmt.Sprintf("\t%s %s, [%s, x17]\n", op, rt, base), imm, true
		case 1: // then the base moves
			if !vector && rd == rn && rn != 31 {
				return
			}
			return fmt.Sprintf("\t%s %s, [%s]\n\tadd %s, %s, x17\n", op, rt, base, base, base), imm, true
		case 3: // at the base moved
			if !vector && rd == rn && rn != 31 {
				return
			}
			return fmt.Sprintf("\t%s %s, [%s, x17]\n\tadd %s, %s, x17\n", op, rt, base, base, base), imm, true
		}
		return

	case enc&0x3A000000 == 0x28000000: // load, store of a pair
		opc, vector, mode, load := enc>>30, enc>>26&1 == 1, enc>>23&3, enc>>22&1 == 1
		imm7 := sext(enc>>15&0x7F, 7)
		if mode == 0 || imm7 == 0 && mode == 2 || engine(rn) || !vector && engine(rd, rt2) || opc == 3 || load && rd == rt2 || rn == 31 && mode != 2 {
			return
		}
		op := "stp"
		if load {
			op = "ldp"
		}
		var a, b string
		var scale uint
		switch {
		case vector:
			a, b = fmt.Sprintf("%c%d", "sdq"[opc], rd), fmt.Sprintf("%c%d", "sdq"[opc], rt2)
			scale = 2 + uint(opc)
		case opc == 1:
			if !load {
				return
			}
			op, a, b, scale = "ldpsw", reg(rd, false, true), reg(rt2, false, true), 2
		default:
			a, b = reg(rd, false, opc == 2), reg(rt2, false, opc == 2)
			scale = 2 + uint(opc>>1)
		}
		if !vector && load && (rd == rn || rt2 == rn) && rn != 31 && mode != 2 {
			return
		}
		base, imm := reg(rn, true, true), uint64(imm7<<scale)
		switch mode {
		case 1: // then the base moves
			return fmt.Sprintf("\t%s %s, %s, [%s]\n\tadd %s, %s, x17\n", op, a, b, base, base, base), imm, true
		case 2:
			return fmt.Sprintf("\tadd x16, %s, x17\n\t%s %s, %s, [x16]\n", base, op, a, b), imm, true
		default: // at the base moved
			return fmt.Sprintf("\tadd x16, %s, x17\n\t%s %s, %s, [x16]\n\tmov %s, x16\n", base, op, a, b, base), imm, true
		}

	case enc&0x1F800000 == 0x13000000: // bitfield moves: the shifts by an immediate
		opc, immr, imms := enc>>29&3, enc>>16&63, enc>>10&63
		top := uint32(31)
		if sf {
			top = 63
		}
		if engine(rd, rn) || enc>>22&1 == 1 != sf || immr > top || imms > top {
			return
		}
		d, n := reg(rd, false, sf), reg(rn, false, sf)
		switch {
		case opc == 2 && imms == top:
			return fmt.Sprintf("\tlsr %s, %s, %s\n", d, n, x17(sf)), uint64(immr), true
		case opc == 0 && imms == top:
			return fmt.Sprintf("\tasr %s, %s, %s\n", d, n, x17(sf)), uint64(immr), true
		case opc == 2 && imms+1 == immr:
			return fmt.Sprintf("\tlsl %s, %s, %s\n", d, n, x17(sf)), uint64(top - imms), true
		}
		return

	case enc&0x1F000000 == 0x0A000000, enc&0x1F200000 == 0x0B000000: // logical, add and sub of a shifted register
		amount := enc >> 10 & 63
		if amount == 0 || engine(rd, rn, rm) || !sf && amount > 31 {
			return
		}
		shift := [...]string{"lsl", "lsr", "asr", "ror"}[enc>>22&3]
		// The same instruction, of x16 in place of the register shifted.
		plain := enc&^(31<<16|63<<10|3<<22) | 16<<16
		return fmt.Sprintf("\t%s %s, %s, %s\n\t.inst 0x%08x\n", shift, reg(16, false, sf), reg(rm, false, sf), x17(sf), plain), uint64(amount), true
	}
	return
}

// bitmask is the value of a logical instruction's immediate.
func bitmask(n, immr, imms uint32, x bool) (uint64, bool) {
	length := bits.Len32(n<<6|^imms&63) - 1
	if length < 1 || !x && n == 1 {
		return 0, false
	}
	size := uint32(1) << length
	levels := size - 1
	s, r := imms&levels, immr&levels
	if s == levels {
		return 0, false
	}
	elem := uint64(1)<<(s+1) - 1
	if r != 0 {
		elem = (elem>>r | elem<<(size-r))
		if size < 64 {
			elem &= uint64(1)<<size - 1
		}
	}
	var v uint64
	for i := uint32(0); i < 64; i += size {
		v |= elem << i
	}
	if !x {
		v &= 0xFFFFFFFF
	}
	return v, true
}
