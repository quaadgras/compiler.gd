// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package thasm is the thasm command (cmd/thasm, and go tool thasm of a go
// command that has it in itself), which translates an arm64 ELF program into a thasm program: a
// stream of gadget references (one 16-byte slot for each instruction: the
// gadget and its operand) and the gadgets that the stream needs, as
// assembly for the engine.
//
//	thasm prog.elf out.thasm [gadgets.S]
//	thasm -set out [corpus.elf...]
//	thasm -kinds kinds.txt corpus.elf...
//
// With the set of an engine (THASM_SET, see thasm -set), gadgets.S has only
// the gadgets that the set lacks, which an engine that is built for the
// program has with it. Without gadgets.S the program is for an engine as it
// is, which loads it as a file: it is an error if the set lacks any. The
// set is then the standard one (thasm -set with no corpus), unless
// THASM_SET names another.
//
// Registers of the program are the registers of the machine, apart from
// four that the engine keeps for itself: x25 (the position in the stream),
// x24 (the engine's state for the thread), x16 (the gadget to run) and x17
// (the operand). The program's own values of those are kept in the state.
package thasm

import (
	"bufio"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/arch/arm64/arm64asm"
)

// Offsets in the engine's state (struct ctx in misc/thimble/thimble.c).
const (
	offG16 = 0
	offG17 = 8
	offG24 = 16
	offG25 = 24
	offSCR = 32
	offVPC = 40
)

var reserved = map[int]int{16: offG16, 17: offG17, 24: offG24, 25: offG25}

const next = "\tldp x16, x17, [x25], #16\n\tbr x16\n"

var conds = [16]string{"eq", "ne", "cs", "cc", "mi", "pl", "vs", "vc", "hi", "ls", "ge", "lt", "gt", "le", "al", "al"}

type gadgets struct {
	index  map[string]uint32
	keys   []string
	bodies []string
	uses   []int
	closed bool // the set of an engine: it has the gadgets it has
	// fallback: an instruction that the set has no gadget for is run with
	// other registers (sideStream), if the set has its kind.
	fallback bool
	id       [2]uint64 // of a set (setID)
}

func (g *gadgets) get(key string, body func() string) uint32 {
	if i, ok := g.index[key]; ok {
		g.uses[i]++
		return i
	}
	i := uint32(len(g.keys))
	g.index[key] = i
	g.keys = append(g.keys, key)
	g.bodies = append(g.bodies, body())
	g.uses = append(g.uses, 1)
	return i
}

var regRE = regexp.MustCompile(`\b[XW](\d+)\b`)

// The functions of the engine's that a program calls by their names, in
// the order of their numbers in the program, and the calls of them (the
// instruction's index, and the number): the loader gives each call its
// operand, the function's number in the engine.
const (
	importCall     = 0xFFFE
	importCallWide = 0xFFFD // more than eight words of arguments
)

var (
	imports     []string
	importIndex = map[string]int{}
	importCalls [][2]uint64
)

// hostGadget calls the function of the host's whose number is the operand,
// as C calls it, on the thread's own stack.
func hostGadget(g *gadgets) uint32 {
	return g.get("host", func() string {
		return "\tadrp x16, PAGE(thimble_host)\n\tadd x16, x16, PAGEOFF(thimble_host)\n\tldr x17, [x16, x17, lsl #3]\n" +
			// (g is kept for a call of the program by the function: callbackEntry.)
			"\tmov x16, sp\n\tstr x16, [x24, #48]\n\tstr x30, [x24, #304]\n\tstr x28, [x24, #288]\n\tldr x16, [x24, #56]\n\tmov sp, x16\n" +
			"\tblr x17\n" +
			"\tldr x16, [x24, #48]\n\tmov sp, x16\n\tldr x30, [x24, #304]\n" + next
	})
}

// hostNamedGadget is hostGadget for a function that the program has by its
// name (the compiler's //gd:unsafe), which is not one of the runtime's own.
func hostNamedGadget(g *gadgets) uint32 {
	return g.get("hostnamed", func() string {
		return "\tadrp x16, PAGE(thimble_host)\n\tadd x16, x16, PAGEOFF(thimble_host)\n\tldr x17, [x16, x17, lsl #3]\n" +
			hostBefore("x17") + "\tldr x16, [x24, #56]\n\tmov sp, x16\n" +
			"\tblr x17\n" + hostAfter
	})
}

// hostBefore and hostAfter are what a gadget that calls a function of the
// engine's that the program has by name or by address has before the call
// (but for the engine's stack) and after it; fn is the register that the
// function's address is in. The program's stack pointer, return address
// and g are kept (g for a call of the program by the function:
// callbackEntry), and the thread is marked as in such a call (incall of
// the engine's ctx: 1), which the program's goroutine is not stopped for.
// After it the mark is taken off, if it is as it was; if it is not, the
// goroutine was made one that is in a system call meanwhile (see
// sys_interrupt and thimble_call of the engine, and godotClaim of the
// runtime), and the program goes on at its code for that (thimble_claims:
// runtime.godotClaimed), with the registers as they are after the call.
//
// Where the program has every call be a system call from its start
// (thimble_eager), nothing of that is done: the function's address is kept,
// and the program goes on at its code that makes the call so
// (thimble_eagers: runtime.godotEager, which ends in hostEagerGadget).
func hostBefore(fn string) string {
	return "\tadrp x16, PAGE(thimble_eager)\n\tldr w16, [x16, PAGEOFF(thimble_eager)]\n\tcbz w16, 8f\n" +
		"\tstr " + fn + ", [x24, #1440]\n\tadrp x16, PAGE(thimble_eagers)\n\tldr x25, [x16, PAGEOFF(thimble_eagers)]\n" + next +
		"8:\n" + hostMark("1")
}

// hostMark keeps where the program is, and marks the thread.
func hostMark(incall string) string {
	return "\tmov x16, sp\n\tstr x16, [x24, #48]\n\tstr x30, [x24, #304]\n\tstr x28, [x24, #288]\n" +
		// (For a claim, which another thread makes: these are written here only.)
		"\tstr x16, [x24, #1424]\n\tstr x30, [x24, #1432]\n" +
		"\tadd x16, x24, #596\n\tmov w30, #" + incall + "\n\tstlr w30, [x16]\n"
}

const hostAfter = "\tldr x16, [x24, #48]\n\tmov sp, x16\n\tldr x30, [x24, #304]\n" +
	"\tadd x9, x24, #596\n" +
	"1:\tldaxr w10, [x9]\n\tsub w11, w10, #1\n\tcbnz w11, 2f\n\tstlxr w11, wzr, [x9]\n\tcbnz w11, 1b\n" + next +
	"2:\tclrex\n\tadrp x9, PAGE(thimble_claims)\n\tldr x25, [x9, PAGEOFF(thimble_claims)]\n" + next

// hostWideGadget is hostNamedGadget for a function of more than eight words of
// arguments: the ninth and those after it, which the program has in x8 to
// x15, are where C has them, on the stack.
func hostWideGadget(g *gadgets) uint32 {
	return g.get("hostwide", func() string {
		return "\tadrp x16, PAGE(thimble_host)\n\tadd x16, x16, PAGEOFF(thimble_host)\n\tldr x17, [x16, x17, lsl #3]\n" +
			hostBefore("x17") + "\tldr x16, [x24, #56]\n" + hostWide + "\tmov sp, x16\n" +
			"\tblr x17\n" + hostAfter
	})
}

const hostWide = "\tstp x8, x9, [x16, #-64]!\n\tstp x10, x11, [x16, #16]\n\tstp x12, x13, [x16, #32]\n\tstp x14, x15, [x16, #48]\n"

// hostIndirectGadget is hostNamedGadget for the function whose address is in
// x27 (the compiler's //gd:unsafe *).
func hostIndirectGadget(g *gadgets) uint32 {
	return g.get("hostindirect", func() string {
		return hostBefore("x27") + "\tldr x16, [x24, #56]\n\tmov sp, x16\n" +
			"\tblr x27\n" + hostAfter
	})
}

// hostEagerGadget is the call of the function that hostBefore kept the
// address of, by the program (SVC $hostEager), which is in a system call:
// the thread is marked as one that was claimed (3), so that the program
// goes on where a system call ends. The words that a function of more
// than eight has on the stack are there, whatever the function is.
func hostEagerGadget(g *gadgets) uint32 {
	return g.get("hosteager", func() string {
		return "\tldr x17, [x24, #1440]\n" + hostMark("3") + "\tldr x16, [x24, #56]\n" + hostWide + "\tmov sp, x16\n" +
			"\tblr x17\n" + hostAfter
	})
}

const hostEager = 44

var sideTest, _ = strconv.Atoi(os.Getenv("THASM_SIDETEST"))

type stat struct{ undecodable, wrapped16, wrappedFull, verbatim, special, fused, normal, side int }

var stats stat

func sext(v uint32, bits uint) int64 {
	return int64(int32(v<<(32-bits))) >> (32 - bits)
}

// guest returns the register that holds the program's register n, loading
// it into tmp when it is one that the engine keeps.
func guest(n int, tmp string) (reg, pre string) {
	if off, ok := reserved[n]; ok {
		return tmp, fmt.Sprintf("\tldr %s, [x24, #%d]\n", tmp, off)
	}
	if n == 31 {
		return "xzr", ""
	}
	return "x" + strconv.Itoa(n), ""
}

// setGuest is the code that sets the program's register n to x17.
func setGuest(n int) string {
	if off, ok := reserved[n]; ok {
		return fmt.Sprintf("\tstr x17, [x24, #%d]\n", off)
	}
	if n == 31 {
		return ""
	}
	return fmt.Sprintf("\tmov x%d, x17\n", n)
}

// verbatim is the gadget for an instruction that neither reads nor changes
// the program counter: the instruction itself, with the program's values
// of the engine's registers swapped in around it when it names them.
func verbatim(enc uint32) string {
	used := map[int]bool{}
	inst, err := arm64asm.Decode([]byte{byte(enc), byte(enc >> 8), byte(enc >> 16), byte(enc >> 24)})
	if enc&0x3F200C00 == 0x38200000 || enc&0x3FA07C00 == 0x08A07C00 {
		// The atomic instructions (swap, add, compare and swap...), which
		// the decoder does not have: three registers at fixed places.
		for _, r := range []uint32{enc >> 16 & 31, enc >> 5 & 31, enc & 31} {
			if r != 31 {
				used[int(r)] = true
			}
		}
	} else if err != nil {
		stats.undecodable++
		if os.Getenv("THASM_VERBOSE") != "" {
			fmt.Fprintf(os.Stderr, "not decoded: %08x\n", enc)
		}
	} else {
		for _, m := range regRE.FindAllStringSubmatch(inst.String(), -1) {
			n, _ := strconv.Atoi(m[1])
			used[n] = true
		}
	}
	ins := fmt.Sprintf("\t.inst 0x%08x\n", enc)
	r16, r24, r25 := used[16] || used[17], used[24], used[25]
	if os.Getenv("THASM_VERBOSE") != "" && (r16 || r24 || r25) {
		fmt.Fprintf(os.Stderr, "wrapped: %08x\n", enc)
	}
	switch {
	case !r16 && !r24 && !r25:
		stats.verbatim++
		return ins + next
	case !r24 && !r25:
		stats.wrapped16++
		return "\tldp x16, x17, [x24]\n" + ins + "\tstp x16, x17, [x24]\n" + next
	}
	stats.wrappedFull++
	t := -1
	for c := 9; c <= 15; c++ {
		if !used[c] {
			t = c
			break
		}
	}
	if t < 0 {
		fmt.Fprintf(os.Stderr, "thasm: no spare register for %s\n", inst)
		os.Exit(1)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\tstr x%d, [x24, #%d]\n\tmov x%d, x24\n", t, offSCR, t)
	if r16 {
		fmt.Fprintf(&b, "\tldp x16, x17, [x%d]\n", t)
	}
	if r25 {
		fmt.Fprintf(&b, "\tstr x25, [x%d, #%d]\n\tldr x25, [x%d, #%d]\n", t, offVPC, t, offG25)
	}
	if r24 {
		fmt.Fprintf(&b, "\tldr x24, [x%d, #%d]\n", t, offG24)
	}
	b.WriteString(ins)
	if r24 {
		fmt.Fprintf(&b, "\tstr x24, [x%d, #%d]\n", t, offG24)
	}
	if r25 {
		fmt.Fprintf(&b, "\tstr x25, [x%d, #%d]\n\tldr x25, [x%d, #%d]\n", t, offG25, t, offVPC)
	}
	if r16 {
		fmt.Fprintf(&b, "\tstp x16, x17, [x%d]\n", t)
	}
	fmt.Fprintf(&b, "\tmov x24, x%d\n\tldr x%d, [x24, #%d]\n", t, t, offSCR)
	return b.String() + next
}

// translate is the stream of the code at lo: the number of the gadget and
// the operand of each instruction. Gadgets that g does not have are added.
//
// kinds is what an operand is, for a program that an engine has where it
// finds room (see the kinds), and quads are the instructions that load 16
// bytes of the text, which is no memory there, by the address of them.
func translate(code []byte, lo uint64, g *gadgets) (slots []uint32, operands []uint64, kinds []uint8, quads []int) {
	hi := lo + uint64(len(code))
	// Where an address of the text is in the stream.
	stream := func(pc uint64) uint64 { return pc * 4 }
	literal := func(addr uint64, size int) (uint64, bool) {
		if addr < lo || addr+uint64(size) > hi {
			return 0, false
		}
		b := code[addr-lo:]
		if size == 4 {
			return uint64(binary.LittleEndian.Uint32(b)), true
		}
		return binary.LittleEndian.Uint64(b), true
	}

	trap := func() uint32 { return g.get("trap", func() string { return "\tbrk #0x7a\n" }) }
	n := len(code) / 4
	slots = make([]uint32, n)
	// THASM_FIXED=1: the gadgets do not depend on the program's immediates,
	// which are their operands (norm). normal has the code of those.
	fixed := os.Getenv("THASM_FIXED") != ""
	normal := map[int]string{}
	operands = make([]uint64, n)
	kinds = make([]uint8, n)
	named := map[int]bool{} // the words that are a function's name (see imports)
	for i := 0; i < n; i++ {
		enc := binary.LittleEndian.Uint32(code[i*4:])
		pc := lo + uint64(i)*4
		if named[i] {
			slots[i] = trap()
			continue
		}
		branch := func(off int64, key string, body func() string) {
			target := uint64(int64(pc) + off)
			if target < lo || target >= hi {
				slots[i] = trap()
				return
			}
			stats.special++
			slots[i], operands[i], kinds[i] = g.get(key, body), stream(target), kindStream
		}
		rt := int(enc & 31)
		switch {
		case enc&0x7C000000 == 0x14000000: // b, bl
			off := sext(enc&0x3FFFFFF, 26) * 4
			if enc>>31 == 1 {
				branch(off, "bl", func() string { return "\tlsr x30, x25, #2\n\tmov x25, x17\n" + next })
			} else {
				branch(off, "b", func() string { return "\tmov x25, x17\n" + next })
			}
		case enc&0xFF000010 == 0x54000000: // b.cond
			cc := conds[enc&15]
			branch(sext(enc>>5&0x7FFFF, 19)*4, "b_"+cc, func() string { return "\tcsel x25, x17, x25, " + cc + "\n" + next })
		case enc&0x7E000000 == 0x34000000: // cbz, cbnz
			op := "cbz"
			if enc>>24&1 == 1 {
				op = "cbnz"
			}
			w := "x"
			if enc>>31 == 0 {
				w = "w"
			}
			branch(sext(enc>>5&0x7FFFF, 19)*4, fmt.Sprintf("%s_%s%d", op, w, rt), func() string {
				r, pre := guest(rt, "x16")
				return pre + fmt.Sprintf("\t%s %s%s, 1f\n", op, w, r[1:]) + next + "1:\tmov x25, x17\n" + next
			})
		case enc&0x7E000000 == 0x36000000: // tbz, tbnz
			op := "tbz"
			if enc>>24&1 == 1 {
				op = "tbnz"
			}
			bit := enc>>31<<5 | enc>>19&31
			branch(sext(enc>>5&0x3FFF, 14)*4, fmt.Sprintf("%s_x%d_%d", op, rt, bit), func() string {
				r, pre := guest(rt, "x16")
				return pre + fmt.Sprintf("\t%s %s, #%d, 1f\n", op, r, bit) + next + "1:\tmov x25, x17\n" + next
			})
		case enc&0xFFFFFC1F == 0xD61F0000, enc&0xFFFFFC1F == 0xD65F0000: // br, ret
			rn := int(enc >> 5 & 31)
			stats.special++
			slots[i] = g.get(fmt.Sprintf("br_x%d", rn), func() string {
				r, pre := guest(rn, "x16")
				return pre + fmt.Sprintf("\tlsl x25, %s, #2\n", r) + next
			})
		case enc&0xFFFFFC1F == 0xD63F0000: // blr
			rn := int(enc >> 5 & 31)
			stats.special++
			slots[i] = g.get(fmt.Sprintf("blr_x%d", rn), func() string {
				r, pre := guest(rn, "x16")
				if pre == "" {
					pre = fmt.Sprintf("\tmov x16, %s\n", r)
				}
				return pre + "\tlsr x30, x25, #2\n\tlsl x25, x16, #2\n" + next
			})
		case enc&0x9F000000 == 0x10000000, enc&0x9F000000 == 0x90000000: // adr, adrp
			imm := sext(enc>>5&0x7FFFF<<2|enc>>29&3, 21)
			value := uint64(int64(pc) + imm)
			if enc>>31 == 1 {
				value = uint64(int64(pc&^0xFFF) + imm<<12)
			}
			stats.special++
			slots[i], operands[i], kinds[i] = g.get(fmt.Sprintf("set_x%d", rt), func() string { return setGuest(rt) + next }), value, kindAddress
		case enc&0x3B000000 == 0x18000000: // ldr (literal)
			addr := uint64(int64(pc) + sext(enc>>5&0x7FFFF, 19)*4)
			opc, vector := enc>>30, enc>>26&1 == 1
			stats.special++
			switch {
			case !vector && opc == 3: // prfm
				slots[i] = g.get("nop", func() string { return next })
			case !vector:
				size := 4
				if opc == 1 {
					size = 8
				}
				v, ok := literal(addr, size)
				if !ok {
					slots[i] = trap()
					break
				}
				if opc == 2 {
					v = uint64(int64(int32(v)))
				}
				slots[i], operands[i] = g.get(fmt.Sprintf("set_x%d", rt), func() string { return setGuest(rt) + next }), v
			case opc == 0, opc == 1:
				size, reg, from := 4, "s", "w17"
				if opc == 1 {
					size, reg, from = 8, "d", "x17"
				}
				v, ok := literal(addr, size)
				if !ok {
					slots[i] = trap()
					break
				}
				slots[i], operands[i] = g.get(fmt.Sprintf("set_%s%d", reg, rt), func() string {
					return fmt.Sprintf("\tfmov %s%d, %s\n", reg, rt, from) + next
				}), v
			default:
				slots[i], operands[i] = g.get(fmt.Sprintf("set_q%d", rt), func() string {
					return fmt.Sprintf("\tldr q%d, [x17]\n", rt) + next
				}), addr
				kinds[i] = kindAddress
				quads = append(quads, i)
			}
		case enc&0xFFFFF000 == 0xD5380000: // mrs of an identification register, which only a kernel can read
			var value uint64
			if enc>>5&0x7F == 6<<3 { // ID_AA64ISAR0_EL1: atomic instructions
				value = 2 << 20
			}
			stats.special++
			slots[i], operands[i] = g.get(fmt.Sprintf("set_x%d", rt), func() string { return setGuest(rt) + next }), value
		case enc&0xFFE0001F == 0xD4000001: // svc
			stats.special++
			if number := enc >> 5 & 0xFFFF; number == 0xFFFC {
				slots[i] = hostIndirectGadget(g)
				break
			} else if number == importCall || number == importCallWide {
				// A function of the engine's by its name (the compiler's
				// //gd:unsafe), which is after the function's return, to
				// a zero. The loader has its number.
				end := i + 1
				for end < n && binary.LittleEndian.Uint32(code[end*4:]) != 0xd65f03c0 {
					end++
				}
				var name []byte
				for j := (end + 1) * 4; j < len(code) && code[j] != 0; j++ {
					name = append(name, code[j])
				}
				for j := end + 1; j <= end+1+len(name)/4 && j < n; j++ {
					named[j] = true
				}
				index, have := importIndex[string(name)]
				if !have {
					index = len(imports)
					importIndex[string(name)] = index
					imports = append(imports, string(name))
				}
				slots[i] = hostNamedGadget(g)
				if number == importCallWide {
					slots[i] = hostWideGadget(g)
				}
				importCalls = append(importCalls, [2]uint64{uint64(i), uint64(index)})
				break
			} else if number == hostEager {
				slots[i] = hostEagerGadget(g)
				break
			} else if number != 0 {
				// A function of the host's, by its number: called as C
				// calls it, on the thread's own stack.
				slots[i], operands[i] = hostGadget(g), uint64(number)
				break
			}
			slots[i] = g.get("svc", func() string { return "\tb SYM(thimble_svc)\n" })
		default:
			if fixed {
				if _, ok := regFields(enc); !ok {
					slots[i] = trap() // not an instruction
					break
				}
				body, operand, ok := norm(enc)
				if g.fallback {
					key := fmt.Sprintf("v%08x", enc)
					if ok {
						key = "n:" + body
					}
					// (THASM_SIDETEST=n: also every nth instruction, as a test.)
					if _, have := g.index[key]; !have || sideTest > 0 && i%sideTest == 0 {
						if s, o, ok := sideStream(g, enc); ok {
							// The stream is after the program's.
							slots[i], operands[i], kinds[i] = g.index["enter"], stream(lo)+16*uint64(len(slots)), kindStream
							slots, operands, kinds = append(slots, s...), append(operands, o...), append(kinds, make([]uint8, len(s))...)
							stats.side++
							break
						}
					}
				}
				if ok {
					stats.normal++
					normal[i] = body
					slots[i], operands[i] = g.get("n:"+body, func() string { return body + next }), operand
					break
				}
			}
			slots[i] = g.get(fmt.Sprintf("v%08x", enc), func() string { return verbatim(enc) })
		}
	}

	// Pairs and triples that run as one gadget. The slots after the first
	// keep their own gadgets, for jumps that land on them.
	// THASM_NOFUSE=1 turns fusing off, or lists the kinds that are off
	// (stackcheck,cond,ret,b,bl).
	off := func(kind string) bool { return strings.Contains(","+os.Getenv("THASM_NOFUSE")+",", ","+kind+",") }
	if !off("1") {
		encAt := func(i int) uint32 { return binary.LittleEndian.Uint32(code[i*4:]) }
		target := func(i int, off int64) (uint64, bool) {
			t := uint64(int64(lo+uint64(i)*4) + off)
			return stream(t), t >= lo && t < hi
		}
		plain := map[uint32]bool{}
		isPlain := func(enc uint32) bool {
			p, ok := plain[enc]
			if !ok {
				i, found := g.index[fmt.Sprintf("v%08x", enc)]
				p = found && !strings.Contains(g.bodies[i], "[x24")
				plain[enc] = p
			}
			return p
		}
		for i := 0; i+1 < n; i++ {
			enc, nx := encAt(i), encAt(i+1)
			// Go's stack check: MOVD 16(g), R16; CMP R16, RSP; BLS, which
			// GOARCH=thasm has with R22 (no register of the engine's).
			if !off("stackcheck") && i+2 < n && encAt(i+2)&0xFF00001F == 0x54000009 &&
				(enc == 0xf9400b90 && nx == 0xeb3063ff || enc == 0xf9400b96 && nx == 0xeb3663ff) {
				if t, ok := target(i+2, sext(encAt(i+2)>>5&0x7FFFF, 19)*4); ok {
					key, body := "stackcheck", "\tldr x16, [x28, #16]\n\tcmp sp, x16\n\tstr x16, [x24]\n"
					if enc == 0xf9400b96 {
						key, body = "stackcheck22", "\tldr x22, [x28, #16]\n\tcmp sp, x22\n"
					}
					slots[i], operands[i], kinds[i] = g.get(key, func() string {
						return body + "\tadd x25, x25, #32\n\tcsel x25, x17, x25, ls\n" + next
					}), t, kindStream
					stats.fused++
					continue
				}
			}
			// A gadget that has an operand of its own takes the jump's
			// from the jump's slot, which is the next one.
			ins, name, own, fetch := fmt.Sprintf("\t.inst 0x%08x\n", enc), fmt.Sprintf("v%08x", enc), false, ""
			if body, is := normal[i]; is {
				ins, name, own, fetch = body, "n:"+body, true, "\tldr x17, [x25, #8]\n"
			} else if !isPlain(enc) {
				continue
			}
			set := func(key string, body func() string, t uint64, kind uint8) {
				if _, have := g.index[key]; !have && g.closed {
					return // (a pair that the engine's set does not have is two gadgets)
				}
				slots[i] = g.get(key, body)
				if !own {
					operands[i], kinds[i] = t, kind
				}
				stats.fused++
			}
			switch {
			case nx&0xFF000010 == 0x54000000 && !off("cond"): // then b.cond
				if t, ok := target(i+1, sext(nx>>5&0x7FFFF, 19)*4); ok {
					cc := conds[nx&15]
					set(name+"_b_"+cc, func() string {
						return ins + fetch + "\tadd x25, x25, #16\n\tcsel x25, x17, x25, " + cc + "\n" + next
					}, t, kindStream)
				}
			case nx == 0xD65F03C0 && !off("ret"): // then ret
				set(name+"_ret", func() string { return ins + "\tlsl x25, x30, #2\n" + next }, operands[i], kinds[i])
			case nx&0xFC000000 == 0x14000000 && !off("b"): // then b
				if t, ok := target(i+1, sext(nx&0x3FFFFFF, 26)*4); ok {
					set(name+"_b", func() string { return ins + fetch + "\tmov x25, x17\n" + next }, t, kindStream)
				}
			case nx&0xFC000000 == 0x94000000 && !off("bl"): // then bl
				if t, ok := target(i+1, sext(nx&0x3FFFFFF, 26)*4); ok {
					set(name+"_bl", func() string {
						return ins + fetch + "\tadd x25, x25, #16\n\tlsr x30, x25, #2\n\tmov x25, x17\n" + next
					}, t, kindStream)
				}
			}
		}
	}

	return slots, operands, kinds, quads
}

// What an operand is to an engine that has the program where it finds
// room, which is known as the program is loaded: a number as it is, a
// place in the stream, or an address of the program's (of its text, which
// is then a place in the stream too, or of its data).
const (
	kindNumber  = 0
	kindStream  = 1
	kindAddress = 2
)

// Main is the command with the arguments args (after its name).
func Main(args []string) {
	args = append([]string{"thasm"}, args...)
	if len(args) >= 3 && args[1] == "-set" {
		buildSet(args[2], args[3:])
		return
	}
	if len(args) >= 3 && args[1] == "-kinds" {
		writeKinds(args[2], args[3:])
		return
	}
	if len(args) != 4 && len(args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: thasm prog.elf out.thasm [gadgets.S]")
		os.Exit(2)
	}
	alone := len(args) == 3 // no gadgets of the program's own
	f, err := elf.Open(args[1])
	check(err)
	text := f.Section(".text")
	if text == nil {
		check(fmt.Errorf("no .text section"))
	}
	code, err := text.Data()
	check(err)
	lo := text.Addr
	g := &gadgets{index: map[string]uint32{}}
	// THASM_SET is a set of gadgets that an engine has (thasm -set): the
	// program's gadgets are those, by their numbers in it, and the ones
	// it does not have are the program's own.
	nset := 0
	if set := os.Getenv("THASM_SET"); set != "" {
		os.Setenv("THASM_FIXED", "1")
		g = loadSet(set)
		nset = len(g.keys)
	}
	if alone && nset == 0 {
		// The standard set, which an engine as it is has.
		g, _ = makeSet(nil)
		nset = len(g.keys)
		// (What the set's making counted is not the program's.)
		for i := range g.uses {
			g.uses[i] = 0
		}
		stats = stat{}
		imports, importIndex, importCalls = nil, map[string]int{}, nil
	}
	slots, operands, kinds, quads := translate(code, lo, g)
	n := len(code) / 4
	// THASM_DUMP=address,count prints the gadgets of the instructions there.
	if dump := os.Getenv("THASM_DUMP"); dump != "" {
		var at uint64
		var count int
		fmt.Sscanf(dump, "%x,%d", &at, &count)
		for i := int((at - lo) / 4); count > 0 && i < n; i, count = i+1, count-1 {
			fmt.Fprintf(os.Stderr, "%x: %-6d %s\n", lo+uint64(i)*4, operands[i], strings.NewReplacer("\n\t", "; ", "\n", "", "\t", "").Replace(g.keys[slots[i]]))
		}
	}

	if alone {
		if len(g.keys) > nset {
			reportMisses(g, nset, slots[:n])
			for i := nset; i < len(g.keys) && i < nset+20; i++ {
				fmt.Fprintf(os.Stderr, "thasm:     %s\n", strings.NewReplacer("\n\t", "; ", "\n", "", "\t", "").Replace(g.keys[i]))
			}
			check(fmt.Errorf("the program has %d kinds of instruction that the engine's set has no gadget for", len(g.keys)-nset))
		}
	}
	// The gadgets, and their addresses in the order of their numbers.
	gadgetsFile := os.DevNull
	if !alone {
		gadgetsFile = args[3]
	}
	out, err := os.Create(gadgetsFile)
	check(err)
	w := bufio.NewWriter(out)
	fmt.Fprintf(w, "// Code generated by thasm from %s. DO NOT EDIT.\n", args[1])
	if nset == 0 {
		writeGadgets(w, g, 0, len(g.keys), "SYM(thimble_gadgets)", "g")
		fmt.Fprintf(w, ".globl SYM(thimble_ngadgets)\nSYM(thimble_ngadgets):\n\t.quad %d\n.globl SYM(thimble_extra)\nSYM(thimble_extra):\n\t.quad 0\n.globl SYM(thimble_set_id)\nSYM(thimble_set_id):\n\t.quad 0, 0\n", len(g.keys))
	} else {
		writeGadgets(w, g, nset, len(g.keys), "SYM(thimble_extra)", "x")
		reportMisses(g, nset, slots[:n])
		fmt.Fprintf(os.Stderr, "thasm: %d instructions are run with other registers (%d gadgets in all)\n", stats.side, len(slots)-n)
	}
	check(w.Flush())
	check(out.Close())

	// The program: what is loaded where, then the stream.
	out, err = os.Create(args[2])
	check(err)
	w = bufio.NewWriter(out)
	put := func(v ...uint64) {
		for _, x := range v {
			check(binary.Write(w, binary.LittleEndian, x))
		}
	}
	// A program that is linked to be anywhere (-buildmode=pie) is one that
	// the engine has where it finds room: its stream, and its data, which
	// are apart by whatever they then are. Its text is not loaded: the
	// addresses of it are a quarter of the stream's, as the gadgets have
	// it, which is no memory of the program's, and the linker's list of
	// the addresses in its data (relocations) says which words to change.
	relocatable := f.Type == elf.ET_DYN
	textLo, textHi := lo, lo+text.Size
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && p.Vaddr <= lo && lo < p.Vaddr+p.Memsz {
			textLo, textHi = p.Vaddr, (p.Vaddr+p.Memsz+0xFFF)&^0xFFF
		}
	}
	inText := func(addr uint64) bool { return addr >= textLo && addr < textHi }
	type load struct {
		addr, size uint64
		data       []byte
	}
	var loads []load
	var dataLo, dataHi uint64 = ^uint64(0), 0
	for _, s := range f.Sections {
		if s.Flags&elf.SHF_ALLOC == 0 || s.Size == 0 {
			continue
		}
		if relocatable && (inText(s.Addr) || s.Flags&elf.SHF_TLS != 0) {
			continue
		}
		l := load{addr: s.Addr, size: s.Size}
		if s.Type != elf.SHT_NOBITS {
			l.data, err = s.Data()
			check(err)
		}
		loads = append(loads, l)
		dataLo, dataHi = min(dataLo, s.Addr), max(dataHi, s.Addr+s.Size)
	}
	var relocs [][2]uint64
	if relocatable {
		if dataLo < textHi {
			check(fmt.Errorf("the program has data below its text"))
		}
		// (16 bytes of the text that an instruction loads are data.)
		if len(quads) > 0 {
			pool := load{addr: (dataHi + 15) &^ 15}
			for _, i := range quads {
				at := operands[i] - lo
				if at+16 > uint64(len(code)) {
					check(fmt.Errorf("an instruction loads what is not in the text"))
				}
				operands[i] = pool.addr + uint64(len(pool.data))
				pool.data = append(pool.data, code[at:at+16]...)
			}
			pool.size = uint64(len(pool.data))
			loads = append(loads, pool)
			dataHi = pool.addr + pool.size
		}
		dataLo &^= 0xFFFF
		for _, s := range f.Sections {
			if s.Type != elf.SHT_RELA || s.Flags&elf.SHF_ALLOC == 0 {
				continue
			}
			data, err := s.Data()
			check(err)
			for ; len(data) >= 24; data = data[24:] {
				at, info, addend := binary.LittleEndian.Uint64(data), binary.LittleEndian.Uint64(data[8:]), binary.LittleEndian.Uint64(data[16:])
				if elf.R_AARCH64(info&0xFFFFFFFF) != elf.R_AARCH64_RELATIVE {
					check(fmt.Errorf("the program has a relocation that is not of an address of its own (%v)", elf.R_AARCH64(info&0xFFFFFFFF)))
				}
				if at < dataLo || at+8 > dataHi {
					continue
				}
				if inText(addend) {
					at |= 1 << 63
				}
				relocs = append(relocs, [2]uint64{at, addend})
			}
		}
	}
	// (The set that the gadgets' numbers are of: none, if the program's
	// engine is built with the program's own.)
	w.WriteString("THASM003")
	put(g.id[0], g.id[1])
	flags := uint64(0)
	if relocatable {
		flags = 1
	}
	put(flags, lo, text.Size, f.Entry, uint64(len(slots)), dataLo, dataHi, uint64(len(loads)))
	for _, l := range loads {
		put(l.addr, l.size, uint64(len(l.data)))
		_, err = w.Write(l.data)
		check(err)
	}
	// (What an operand is, in the gadget's word: see the loader.)
	for i := range slots {
		kind := uint64(kinds[i])
		if kind == kindAddress && !inText(operands[i]) {
			kind = 3
		}
		put(uint64(slots[i])|kind<<62, operands[i])
	}
	put(uint64(len(imports)))
	for _, name := range imports {
		put(uint64(len(name)))
		w.WriteString(name)
	}
	put(uint64(len(importCalls)))
	for _, call := range importCalls {
		put(call[0], call[1])
	}
	put(uint64(len(relocs)))
	for _, r := range relocs {
		put(r[0], r[1])
	}
	check(w.Flush())
	check(out.Close())

	if os.Getenv("THASM_FIXED") != "" {
		fmt.Fprintf(os.Stderr, "thasm: %d instructions have their immediate as the operand\n", stats.normal)
	}
	fmt.Fprintf(os.Stderr, "thasm: %d instructions, %d gadgets (%d plain, %d using x16/x17, %d using x24/x25, %d control or address), %d not decoded, %d fused\n",
		n, len(g.keys), stats.verbatim, stats.wrapped16, stats.wrappedFull, stats.special, stats.undecodable, stats.fused)
	// How much of the program runs through the wrapped gadgets.
	var plain, wrapped int
	for i, key := range g.keys {
		if strings.HasPrefix(key, "v") && strings.Contains(g.bodies[i], "[x24") {
			wrapped += g.uses[i]
		} else {
			plain += g.uses[i]
		}
	}
	fmt.Fprintf(os.Stderr, "thasm: %d of %d instructions name a register of the engine's\n", wrapped, plain+wrapped)
}

// asmNames are how the assembly names what is the engine's, for Apple's
// systems and for the others (ELF): the gadgets are the same text for both.
const asmNames = `#ifndef SYM
#ifdef __APPLE__
#define SYM(x) _##x
#define PAGE(x) _##x@PAGE
#define PAGEOFF(x) _##x@PAGEOFF
#else
#define SYM(x) x
#define PAGE(x) x
#define PAGEOFF(x) :lo12:x
#endif
#endif
`

// writeGadgets writes the gadgets from to (not included) and the table of
// their addresses, which is named table.
func writeGadgets(w *bufio.Writer, g *gadgets, from, to int, table, label string) {
	fmt.Fprint(w, asmNames)
	fmt.Fprintf(w, ".text\n")
	spread := os.Getenv("THASM_SPREAD") // (a trial: bytes between gadgets)
	for i := from; i < to; i++ {
		if spread != "" {
			fmt.Fprintf(w, ".space %s\n", spread)
		}
		fmt.Fprintf(w, ".p2align 2\n%s%d: // %s\n%s", label, i, strings.NewReplacer("\n\t", "; ", "\n", "", "\t", "").Replace(g.keys[i]), g.bodies[i])
	}
	fmt.Fprintf(w, ".data\n.p2align 3\n.globl %s\n%s:\n", table, table)
	for i := from; i < to; i++ {
		fmt.Fprintf(w, "\t.quad %s%d\n", label, i)
	}
	fmt.Fprintf(w, "\t.quad 0\n")
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "thasm:", err)
		os.Exit(1)
	}
}
