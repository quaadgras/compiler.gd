// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package thasm

import (
	"bufio"
	"crypto/sha256"
	"debug/elf"
	_ "embed"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/arch/arm64/arm64asm"
)

// A set of gadgets is what an engine is built with: it does not depend on
// the programs it runs. It is made from a corpus of programs, of which it
// takes the kinds of instruction (an instruction without its registers and
// its immediate) and has the gadgets for the registers of every program.

// gpRegs are the general registers of a program's instructions: all but
// the engine's four, the platform's (18) and the assembler's (27), which
// is part of the kind of an instruction that names it, as the stack
// pointer and zero are (so those have fewer combinations).
var gpRegs = []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 19, 20, 21, 22, 23, 26, 28, 29, 30}

// A field is a register of an instruction: where its number is, and
// whether it is a floating-point (or vector) register.
type field struct {
	pos  uint
	fp   bool
	tied bool // the register is also at 16 (both arguments of CSINC)
}

// set is the instruction with the field's register v.
func (fl field) set(enc, v uint32) uint32 {
	enc = enc&^(31<<fl.pos) | v<<fl.pos
	if fl.tied {
		enc = enc&^(31<<16) | v<<16
	}
	return enc
}

var (
	tokenRE = regexp.MustCompile(`[A-Za-z0-9_#.-]+`)
	regTok  = regexp.MustCompile(`^([A-Z])(\d+)(\..*)?$`)
)

// special reports whether an instruction is one that translate has its
// own gadgets for (jumps, addresses, system calls).
func special(enc uint32) bool {
	return enc&0x7C000000 == 0x14000000 || enc&0xFF000010 == 0x54000000 || enc&0x7E000000 == 0x34000000 ||
		enc&0x7E000000 == 0x36000000 || enc&0xFFFFFC1F == 0xD61F0000 || enc&0xFFFFFC1F == 0xD65F0000 ||
		enc&0xFFFFFC1F == 0xD63F0000 || enc&0x9F000000 == 0x10000000 || enc&0x9F000000 == 0x90000000 ||
		enc&0x3B000000 == 0x18000000 || enc&0xFFFFF000 == 0xD5380000 || enc&0xFFE0001F == 0xD4000001
}

func decode(enc uint32) (arm64asm.Inst, error) {
	return arm64asm.Decode([]byte{byte(enc), byte(enc >> 8), byte(enc >> 16), byte(enc >> 24)})
}

// regFields finds the registers of an instruction, by changing each place
// a register's number can be and looking at what the instruction becomes.
// A register that is the stack pointer or zero (31) is part of the kind.
func regFields(enc uint32) (fields []field, ok bool) {
	if enc&0x3F200C00 == 0x38200000 || enc&0x3FA07C00 == 0x08A07C00 {
		// The atomic instructions, which the decoder does not have.
		for _, pos := range []uint{0, 5, 16} {
			if v := enc >> pos & 31; v != 31 && v != 27 {
				fields = append(fields, field{pos: pos})
			}
		}
		return fields, true
	}
	inst, err := decode(enc)
	if err != nil {
		return nil, false
	}
	was := tokenRE.FindAllString(inst.String(), -1)
	// probe reports whether changing the places changes only registers'
	// numbers, and whether they are floating-point registers.
	probe := func(places ...uint) (is, fp bool) {
		v := enc >> places[0] & 31
		if v == 31 {
			return false, false
		}
		gp27 := v == 27 // (if it is a general register: see below)
		alt := v ^ 1
		if alt == 31 {
			alt = v ^ 2
		}
		changed := enc
		for _, pos := range places {
			if enc>>pos&31 != v {
				return false, false
			}
			changed = changed&^(31<<pos) | alt<<pos
		}
		other, err := decode(changed)
		if err != nil || other.Op != inst.Op {
			return false, false
		}
		now := tokenRE.FindAllString(other.String(), -1)
		if len(now) != len(was) {
			return false, false
		}
		for i := range was {
			if was[i] == now[i] {
				continue
			}
			a, b := regTok.FindStringSubmatch(was[i]), regTok.FindStringSubmatch(now[i])
			if a == nil || b == nil || a[1] != b[1] || a[3] != b[3] || a[2] != strconv.Itoa(int(v)) || b[2] != strconv.Itoa(int(alt)) {
				return false, false
			}
			is, fp = true, a[1] != "X" && a[1] != "W"
		}
		if gp27 && !fp {
			return false, false // the assembler's register: part of the kind
		}
		return is, fp
	}
	found := map[uint]bool{}
	for _, pos := range []uint{0, 5, 10, 16} {
		if is, fp := probe(pos); is {
			fields = append(fields, field{pos: pos, fp: fp})
			found[pos] = true
		}
	}
	// Two places that are one register (CINC: both arguments of CSINC).
	if !found[5] && !found[16] {
		if is, fp := probe(5, 16); is {
			fields = append(fields, field{pos: 5, fp: fp, tied: true})
		}
	}
	return fields, true
}

// memSmall reports whether an instruction's immediate stays in its gadget,
// with the immediates its kind has: count of them, where in the
// instruction, and the first. They are the small offsets of loads and
// stores (an offset as the operand is slow: the address waits for the
// stream) and what the stack pointer moves by: an operand is read from
// where the program is, which a return has from the stack, so a stack
// pointer that an operand moves makes every call wait for the one before.
func memSmall(enc uint32) (is bool, pos, width uint, first, count, step int32) {
	sp := enc>>5&31 == 31
	switch {
	case enc&0x3B000000 == 0x39000000: // unsigned offset, in units of the size
		limit := uint32(16)
		if sp {
			limit = 64
		}
		return enc>>10&0xFFF < limit, 10, 12, 0, int32(limit), 1
	case enc&0x3B200C00 == 0x38000000: // unscaled: the few below the stack pointer
		imm := int32(sext(enc>>12&0x1FF, 9))
		return sp && imm >= -64 && imm < 0 && imm%8 == 0, 12, 9, -64, 8, 8
	case enc&0x3B200400 == 0x38000400: // the stack pointer moved before or after
		imm := int32(sext(enc>>12&0x1FF, 9))
		return sp && imm%8 == 0, 12, 9, -256, 64, 8
	case enc&0x7FC003FF == 0x110003FF, enc&0x7FC003FF == 0x510003FF: // add, sub of the stack pointer, to it
		imm := int32(enc >> 10 & 0xFFF)
		return imm%16 == 0 && imm > 0 && imm <= 1024, 10, 12, 16, 64, 16
	}
	return false, 0, 0, 0, 0, 0
}

// setLimit is the most register combinations a kind has all of; a kind of
// more has those with its first register one of the others.
var setLimit = 2048

// The standard set is of the kinds of instruction in kinds.txt: one
// instruction of each (and each instruction that names a register of the
// engine's), which thasm -kinds adds those of a corpus to. It is the set of
// thasm -set with no corpus, so an engine and a translator of the same
// version of thasm have the same one.
//
//go:embed kinds.txt
var standardKinds string

// A text is the code of a program of the corpus, and its address.
type text struct {
	code []byte
	addr uint64
}

// texts are the corpus's, or the standard set's instructions if there is
// no corpus.
func texts(corpus []string) (list []text) {
	if len(corpus) == 0 {
		var code []byte
		for _, line := range strings.Fields(standardKinds) {
			enc, err := strconv.ParseUint(line, 16, 32)
			check(err)
			code = binary.LittleEndian.AppendUint32(code, uint32(enc))
		}
		return []text{{code, 0x8000000000}}
	}
	for _, name := range corpus {
		f, err := elf.Open(name)
		check(err)
		code, err := f.Section(".text").Data()
		check(err)
		list = append(list, text{code, f.Section(".text").Addr})
		f.Close()
	}
	return list
}

// writeKinds adds the kinds of the corpus's instructions to the file (the
// standard set's kinds.txt, of the next build of thasm): an instruction of
// each kind, the least of those there are, since a kind is told by more of
// an instruction than its registers' places (which of them are the same).
func writeKinds(out string, corpus []string) {
	programs := texts(corpus)
	before := 0
	if data, err := os.ReadFile(out); err == nil {
		var code []byte
		for _, line := range strings.Fields(string(data)) {
			enc, err := strconv.ParseUint(line, 16, 32)
			check(err)
			code = binary.LittleEndian.AppendUint32(code, uint32(enc))
			before++
		}
		programs = append(programs, text{code, 0})
	}
	kindOf := map[uint32]string{}
	_, own := corpusKinds(programs, nil, kindOf)
	least := map[string]uint32{}
	for enc, id := range kindOf {
		if have, ok := least[id]; !ok || enc < have {
			least[id] = enc
		}
	}
	encs := own
	for _, enc := range least {
		encs = append(encs, enc)
	}
	sort.Slice(encs, func(i, j int) bool { return encs[i] < encs[j] })
	var b strings.Builder
	for _, enc := range encs {
		fmt.Fprintf(&b, "%08x\n", enc)
	}
	check(os.WriteFile(out, []byte(b.String()), 0o644))
	fmt.Fprintf(os.Stderr, "thasm: %d instructions (%d more than before)\n", len(encs), len(encs)-before)
}

// A kind is an instruction with the first registers in its fields.
type kind struct {
	enc    uint32
	fields []field
}

// corpusKinds returns the kinds of the programs' instructions, by their
// names, and the instructions that name a register of the engine's, which
// are gadgets as they are. counts and kindOf, if they are given, are how
// often each instruction is there and the name of its kind.
func corpusKinds(programs []text, counts map[uint32]int, kindOf map[uint32]string) (kinds map[string]kind, own []uint32) {
	kinds = map[string]kind{}
	seen := map[uint32]bool{}
	for _, program := range programs {
		code := program.code
		for i := 0; i+4 <= len(code); i += 4 {
			enc := binary.LittleEndian.Uint32(code[i:])
			if special(enc) {
				continue
			}
			if counts != nil {
				counts[enc]++
			}
			if seen[enc] {
				continue
			}
			seen[enc] = true
			fields, ok := regFields(enc)
			if !ok {
				continue
			}
			if _, _, normal := norm(enc); !normal && strings.Contains(verbatim(enc), "[x24") {
				own = append(own, enc)
				continue
			}
			canon := enc
			id := ""
			for n, fl := range fields {
				canon = fl.set(canon, uint32(n+1))
				id += fmt.Sprintf("/%d", fl.pos)
			}
			if is, pos, width, first, _, _ := memSmall(enc); is {
				canon = canon&^((1<<width-1)<<pos) | uint32(first)&(1<<width-1)<<pos
			}
			if body, _, normal := norm(canon); normal {
				id = "n:" + body + id
			} else {
				id = fmt.Sprintf("%08x", canon) + id
			}
			if kindOf != nil {
				kindOf[enc] = id
			}
			if _, have := kinds[id]; !have {
				kinds[id] = kind{canon, fields}
			}
		}
	}
	return kinds, own
}

// buildSet writes the set of the corpus (the standard set, if there is
// none): out.S, for the engine, and out.set, which a program is translated
// with (THASM_SET=out; the standard set needs none).
func buildSet(out string, corpus []string) {
	g, report := makeSet(corpus)
	file, err := os.Create(out + ".S")
	check(err)
	w := bufio.NewWriter(file)
	fmt.Fprintf(w, "// Code generated by thasm -set. DO NOT EDIT.\n")
	writeGadgets(w, g, 0, len(g.keys), "SYM(thimble_gadgets)", "g")
	fmt.Fprintf(w, ".globl SYM(thimble_ngadgets)\nSYM(thimble_ngadgets):\n\t.quad %d\n", len(g.keys))
	fmt.Fprintf(w, ".globl SYM(thimble_set_id)\nSYM(thimble_set_id):\n\t.quad %#x, %#x\n", g.id[0], g.id[1])
	check(w.Flush())
	check(file.Close())
	file, err = os.Create(out + ".set")
	check(err)
	check(gob.NewEncoder(file).Encode(struct{ Keys, Bodies []string }{g.keys, g.bodies}))
	check(file.Close())
	fmt.Fprint(os.Stderr, report)
}

// makeSet returns the set of the corpus, or the standard set, and what
// there is to say of it. quiet is for a set that is not what was asked for.
func makeSet(corpus []string) (*gadgets, string) {
	quiet := len(corpus) == 0
	if v := os.Getenv("THASM_SETMAX"); v != "" {
		setLimit, _ = strconv.Atoi(v)
	}
	os.Setenv("THASM_FIXED", "1")
	counts := map[uint32]int{}    // how often each instruction is in the corpus
	kindOf := map[uint32]string{} // and its kind
	programs := texts(corpus)
	kinds, own := corpusKinds(programs, counts, kindOf)
	var instructions int
	for _, n := range counts {
		instructions += n
	}
	ids := make([]string, 0, len(kinds))
	for id := range kinds {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	sort.Slice(own, func(i, j int) bool { return own[i] < own[j] })

	// A program of every gadget, which is translated as any other.
	var code []byte
	emit := func(encs ...uint32) {
		for _, enc := range encs {
			code = binary.LittleEndian.AppendUint32(code, enc)
		}
	}
	const self = 0 // a jump to itself
	// The jumps, addresses and system calls, of every register.
	emit(0x14000000, 0x94000000, 0x15FFFFFF, 0xD503201F, 0xD4000001, 0xD4000021, 0xD8000000)
	for cc := uint32(0); cc < 14; cc++ {
		emit(0x54000000 | cc)
	}
	for r := uint32(0); r < 32; r++ {
		for _, op := range []uint32{0x34000000, 0x35000000, 0xB4000000, 0xB5000000} {
			emit(op | r)
		}
		for bit := uint32(0); bit < 64; bit++ {
			emit(0x36000000|bit>>5<<31|bit&31<<19|r, 0x37000000|bit>>5<<31|bit&31<<19|r)
		}
		emit(0xD61F0000|r<<5, 0xD63F0000|r<<5, 0x10000000|r, 0xD5380000|r)
		emit(0x18000000|r, 0x58000000|r, 0x98000000|r, 0x1C000000|r, 0x5C000000|r, 0x9C000000|r)
	}
	emit(0xf9400b90, 0xeb3063ff, 0x54000009, 0xf9400b96, 0xeb3663ff, 0x54000009)
	emit(own...)

	var expanded int
	sizes := map[string]int{}
	full := map[string]int{}  // the gadgets of a kind with all its registers
	skip := map[string]bool{} // the kinds that have only the registers of sideStream
	run := func() {
		for _, id := range ids {
			k := kinds[id]
			// The kind with the registers that an instruction of any others is
			// run with (sideStream): every way its registers are the same.
			{
				isMem, pos, width, start, count, step := memSmall(k.enc)
				if !isMem {
					count = 1
				}
				var each func(n int, enc uint32, gp, fp uint32)
				each = func(n int, enc uint32, gp, fp uint32) {
					if n == len(k.fields) {
						for i := int32(0); i < count; i++ {
							if isMem {
								enc = enc&^((1<<width-1)<<pos) | uint32(start+i*step)&(1<<width-1)<<pos
							}
							emit(enc)
						}
						return
					}
					fl := k.fields[n]
					if fl.fp {
						for c := uint32(0); c <= fp && c < 4; c++ {
							each(n+1, fl.set(enc, sideFP+c), gp, max(fp, c+1))
						}
					} else {
						for c := uint32(0); c <= gp && c < 4; c++ {
							each(n+1, fl.set(enc, sideGP+c), max(gp, c+1), fp)
						}
					}
				}
				each(0, k.enc, 0, 0)
			}
			if skip[id] {
				continue
			}
			// The combinations of the kind's registers.
			combos := [][]uint32{nil}
			size := 1
			for _, fl := range k.fields {
				if fl.fp {
					size *= 32
				} else {
					size *= len(gpRegs)
				}
			}
			first := -1 // the register that is one of the others
			if size > setLimit && len(k.fields) > 2 && k.fields[0].pos == 0 {
				first = 0
			} else if size > setLimit {
				continue
			}
			for n, fl := range k.fields {
				if n == first {
					continue
				}
				values := gpRegs
				if fl.fp {
					values = make([]uint32, 32)
					for i := range values {
						values[i] = uint32(i)
					}
				}
				var next [][]uint32
				for _, c := range combos {
					for _, v := range values {
						next = append(next, append(append([]uint32(nil), c...), v))
					}
				}
				combos = next
			}
			if first == 0 && len(combos)*2 > 4*setLimit {
				continue
			}
			isMem, pos, width, start, count, step := memSmall(k.enc)
			if !isMem {
				count = 1
			}
			// The pairs that are one gadget: a comparison and the jump by it;
			// and a jump, a call or a return after a move, an addition of a
			// constant, a load or store of 8 bytes by the stack pointer, a
			// pair loaded by it, or an instruction of one register.
			e := k.enc
			text, _, normal := norm(e)
			line := normal && strings.Count(text, "\n") == 1
			zr := line && (strings.Contains(text, " xzr,") || strings.Contains(text, " wzr,"))
			flags := zr && (strings.HasPrefix(text, "\tsubs ") || strings.HasPrefix(text, "\tadds ") || strings.HasPrefix(text, "\tands ")) ||
				!normal && e&31 == 31 && e>>10&63 == 0 && (e&0x3F200000 == 0x2B000000 || e&0x7F200000 == 0x6A000000) ||
				e&0xFF20FC07 == 0x1E202000
			jumps := e&0xFFE0FFE0 == 0xAA0003E0 ||
				line && (strings.HasPrefix(text, "\tadd ") || strings.HasPrefix(text, "\tsub ")) ||
				normal && strings.Contains(text, " sp, x17\n\tldp ") ||
				len(k.fields) <= 1 && (!isMem || e&0xFFC00000 == 0xF9400000 || e&0xFFC00000 == 0xF9000000)
			if isMem && e>>26&1 == 1 && e>>5&31 != 31 {
				count /= 2 // (floating-point registers by another: the nearest offsets)
			}
			put := func(enc uint32) {
				for i := int32(0); i < count; i++ {
					e := enc
					if isMem {
						e = e&^((1<<width-1)<<pos) | uint32(start+i*step)&(1<<width-1)<<pos
					}
					expanded++
					emit(e)
					if flags {
						for cc := uint32(0); cc < 14; cc++ {
							emit(e, 0x54000000|cc)
						}
					}
					if jumps {
						emit(e, 0xD65F03C0, e, 0x14000000|self, e, 0x94000000|self)
					}
				}
			}
			before := len(code)
			for _, c := range combos {
				enc := k.enc
				if first == 0 {
					// The first register is each of the others of its sort.
					for n, fl := range k.fields[1:] {
						if fl.fp != k.fields[0].fp {
							continue
						}
						e := enc&^31 | c[n]
						for m, fl := range k.fields[1:] {
							e = fl.set(e, c[m])
						}
						put(e)
					}
					continue
				}
				for n, fl := range k.fields {
					enc = fl.set(enc, c[n])
				}
				put(enc)
			}
			// (Roughly its gadgets: a jump after an instruction is not one.)
			variants := 1
			if flags {
				variants += 14
			}
			if jumps {
				variants += 3
			}
			full[id] = (len(code) - before) / 4 * variants / (2*variants - 1)
			sizes[fmt.Sprintf("%-44s %d registers, %d offsets, %d variants", strings.NewReplacer("\n\t", "; ", "\n", "", "\t", "").Replace(id), len(k.fields), count, variants)] = (len(code) - before) / 4 * variants / (2*variants - 1)
		}
	}
	// THASM_SETBUDGET is how many gadgets the kinds have with all their
	// registers: the kinds that the corpus has most of, for their size.
	// The others are run with other registers (sideStream), slowly.
	mark := len(code)
	run()
	code = code[:mark]
	uses := map[string]int{}
	total := 0
	for enc, id := range kindOf {
		uses[id] += counts[enc]
		total += counts[enc]
	}
	ranked := make([]string, 0, len(full))
	for id := range full {
		if full[id] > 0 {
			ranked = append(ranked, id)
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if x, y := uses[a]*full[b], uses[b]*full[a]; x != y {
			return x > y
		}
		return a < b
	})
	budget, _ := strconv.Atoi(os.Getenv("THASM_SETBUDGET"))
	size, covered, report := 0, 0, 25000
	for _, id := range ranked {
		if budget > 0 && size+full[id] > budget {
			skip[id] = true
			continue
		}
		size += full[id]
		covered += uses[id]
		for size >= report {
			if !quiet {
				fmt.Fprintf(os.Stderr, "thasm: %7d gadgets: the kinds of %.2f%% of the corpus's instructions have all their registers\n", size, 100*float64(covered)/float64(total))
			}
			report *= 2
		}
	}
	if !quiet {
		fmt.Fprintf(os.Stderr, "thasm: %7d gadgets: the kinds of %.2f%% of the corpus's instructions have all their registers (%d of %d kinds)\n", size, 100*float64(covered)/float64(total), len(ranked)-len(skip), len(kinds))
	}
	expanded, sizes = 0, map[string]int{}
	run()

	if os.Getenv("THASM_VERBOSE") != "" {
		names := make([]string, 0, len(sizes))
		for name := range sizes {
			names = append(names, name)
		}
		sort.Slice(names, func(i, j int) bool { return sizes[names[i]] > sizes[names[j]] })
		for _, name := range names[:min(45, len(names))] {
			fmt.Fprintf(os.Stderr, "%7d %s\n", sizes[name], name)
		}
	}

	g := &gadgets{index: map[string]uint32{}}
	sideGadgets(g)
	hostGadget(g)
	hostNamedGadget(g)
	hostWideGadget(g)
	hostIndirectGadget(g)
	hostEagerGadget(g)
	translate(code, 0x8000000000, g)
	// What is left of the corpus is as it is: the hand-written assembly
	// of the packages that every program has (vector instructions of
	// three registers and the like). No pair is added for it.
	// (Not what can be run with other registers: see sideStream.)
	general := len(g.keys)
	g.closed, g.fallback = true, true
	if len(corpus) > 0 { // (the standard set is of its kinds alone)
		for _, program := range programs {
			translate(program.code, program.addr, g)
		}
	}
	if !quiet {
		fmt.Fprintf(os.Stderr, "thasm: %d gadgets are of the corpus's own instructions\n", len(g.keys)-general)
	}
	g.id = setID(g.keys, g.bodies)
	var bytes int
	for _, body := range g.bodies {
		bytes += 4 * strings.Count(body, "\n")
	}
	return g, fmt.Sprintf("thasm: a set of %d gadgets (%.1f MB of code) from %d kinds of instruction in %d instructions; %d as they are (they name a register of the engine's)\n",
		len(g.keys), float64(bytes)/(1<<20), len(kinds), instructions, len(own))
}

// setID is what a set is known by: a program that is translated with a
// set is of the engine that has the set of the same gadgets, in the same
// order (the program has their numbers).
func setID(keys, bodies []string) (id [2]uint64) {
	h := sha256.New()
	for i := range keys {
		fmt.Fprintf(h, "%d %s\n%s\n", len(keys[i]), keys[i], bodies[i])
	}
	sum := h.Sum(nil)
	return [2]uint64{binary.LittleEndian.Uint64(sum), binary.LittleEndian.Uint64(sum[8:])}
}

// loadSet reads a set that buildSet wrote.
func loadSet(name string) *gadgets {
	file, err := os.Open(name + ".set")
	check(err)
	defer file.Close()
	var set struct{ Keys, Bodies []string }
	check(gob.NewDecoder(bufio.NewReader(file)).Decode(&set))
	g := &gadgets{index: make(map[string]uint32, len(set.Keys)), keys: set.Keys, bodies: set.Bodies, uses: make([]int, len(set.Keys)), closed: true, fallback: true}
	g.id = setID(set.Keys, set.Bodies)
	for i, key := range set.Keys {
		g.index[key] = uint32(i)
	}
	return g
}

// reportMisses says how much of a program the set does not have.
func reportMisses(g *gadgets, nset int, slots []uint32) {
	missed := map[uint32]int{}
	total := 0
	for _, s := range slots {
		if int(s) >= nset {
			missed[s]++
			total++
		}
	}
	fmt.Fprintf(os.Stderr, "thasm: the set does not have %d gadgets, of %d of the %d instructions (%.2f%%)\n",
		len(missed), total, len(slots), 100*float64(total)/float64(len(slots)))
	// Why: by what the instruction is.
	why := map[string]int{}
	for id, n := range missed {
		key := g.keys[id]
		var enc uint32
		fmt.Sscanf(key, "v%08x", &enc)
		fields, _ := regFields(enc)
		switch {
		case strings.Contains(key, "ldp ") || strings.Contains(key, "stp ") || strings.HasPrefix(key, "v") && enc&0x3A000000 == 0x28000000:
			why["a pair of registers loaded or stored by another than the stack pointer"] += n
		case strings.Contains(g.bodies[id], "[x24"):
			why["names a register of the engine's"] += n
		case strings.HasPrefix(key, "v") && len(fields) >= 3:
			why["three or more different registers"] += n
		case strings.HasPrefix(key, "n:") && strings.Contains(key, ".inst"):
			why["a shifted register and two others"] += n
		case strings.HasPrefix(key, "v") && len(fields) <= 2:
			why["a kind of instruction that the corpus does not have"] += n
		default:
			why["other"] += n
		}
	}
	for reason, n := range why {
		fmt.Fprintf(os.Stderr, "thasm: %6d %s\n", n, reason)
	}
	if os.Getenv("THASM_VERBOSE") == "" {
		return
	}
	ids := make([]uint32, 0, len(missed))
	for id := range missed {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return missed[ids[i]] > missed[ids[j]] })
	for _, id := range ids[:min(40, len(ids))] {
		text := ""
		var enc uint32
		if n, _ := fmt.Sscanf(g.keys[id], "v%08x", &enc); n == 1 {
			if inst, err := decode(enc); err == nil {
				text = "  " + inst.String()
			}
		}
		fmt.Fprintf(os.Stderr, "%6d %s%s\n", missed[id], strings.NewReplacer("\n\t", "; ", "\n", "", "\t", "").Replace(g.keys[id]), text)
	}
}

// An instruction that the engine's set has no gadget for, because of its
// registers, is run with other registers, which the set has its kind for:
// the first registers of sideGP and sideFP, the same ones where the
// instruction's are the same. Its gadget (enter) goes to a stream of its
// own, after the program's, that
//
//   - stores the instruction's registers in the thread's state,
//   - saves the registers that take their place there, and loads them
//     with the instruction's,
//   - runs the instruction of those registers,
//   - stores them, restores them, and loads the instruction's registers
//     with what was stored,
//
// and goes back (leave). The engine's own registers, whose values for the
// program are in the thread's state, are loaded from there and stored
// there. It is some twenty gadgets for an instruction of three registers.
const (
	sideGP, sideFP = 9, 28

	// Where in the thread's state (struct ctx of misc/thimble/thimble.c).
	sideTmp, sideSave, sideBack, sideTmpFP, sideSaveFP = 320, 352, 384, 400, 464
)

// sideGadgets adds the gadgets of such streams to a set.
func sideGadgets(g *gadgets) {
	g.get("enter", func() string { return fmt.Sprintf("\tstr x25, [x24, #%d]\n\tmov x25, x17\n", sideBack) + next })
	g.get("leave", func() string { return fmt.Sprintf("\tldr x25, [x24, #%d]\n", sideBack) + next })
	for r := 0; r < 32; r++ {
		if _, engine := reserved[r]; !engine && r < 31 {
			sideMove(g, "str", "x", r)
			sideMove(g, "ldr", "x", r)
		}
		sideMove(g, "str", "q", r)
		sideMove(g, "ldr", "q", r)
	}
}

// sideMove is the gadget that stores a register in the thread's state, or
// loads it from there, at the operand.
func sideMove(g *gadgets, op, class string, r int) uint32 {
	return g.get(fmt.Sprintf("ctx%s_%s%d", op, class, r), func() string {
		return fmt.Sprintf("\t%s %s%d, [x24, x17]\n", op, class, r) + next
	})
}

// sideStream is the stream that runs an instruction with other registers:
// the gadgets and their operands. ok is false if the set does not have
// the instruction's kind.
func sideStream(g *gadgets, enc uint32) (slots []uint32, operands []uint64, ok bool) {
	fields, _ := regFields(enc)
	type use struct {
		reg, canon uint32
		fp         bool
		tmp, save  uint64
		engine     bool
	}
	var uses []use
	var ngp, nfp uint32
	canon := enc
	for _, fl := range fields {
		reg := enc >> fl.pos & 31
		at := -1
		for i, u := range uses {
			if u.reg == reg && u.fp == fl.fp {
				at = i
			}
		}
		if at < 0 {
			u := use{reg: reg, fp: fl.fp}
			if fl.fp {
				u.canon, u.tmp, u.save = sideFP+nfp, uint64(sideTmpFP+16*nfp), uint64(sideSaveFP+16*nfp)
				nfp++
			} else {
				u.canon, u.tmp, u.save = sideGP+ngp, uint64(sideTmp+8*ngp), uint64(sideSave+8*ngp)
				ngp++
				if off, is := reserved[int(reg)]; is {
					u.tmp, u.engine = uint64(off), true
				}
			}
			at = len(uses)
			uses = append(uses, u)
		}
		canon = fl.set(canon, uses[at].canon)
	}
	if len(uses) == 0 || ngp > 4 || nfp > 4 {
		return nil, nil, false
	}
	key, body, operand := fmt.Sprintf("v%08x", canon), "", uint64(0)
	if text, op, normal := norm(canon); normal {
		key, body, operand = "n:"+text, text, op
	}
	run, have := g.index[key]
	if !have {
		return nil, nil, false
	}
	_ = body
	add := func(gadget uint32, operand uint64) {
		slots, operands = append(slots, gadget), append(operands, operand)
	}
	class := func(u use) string {
		if u.fp {
			return "q"
		}
		return "x"
	}
	for _, u := range uses {
		if !u.engine {
			add(sideMove(g, "str", class(u), int(u.reg)), u.tmp)
		}
	}
	for _, u := range uses {
		add(sideMove(g, "str", class(u), int(u.canon)), u.save)
	}
	for _, u := range uses {
		add(sideMove(g, "ldr", class(u), int(u.canon)), u.tmp)
	}
	add(run, operand)
	for _, u := range uses {
		add(sideMove(g, "str", class(u), int(u.canon)), u.tmp)
	}
	for _, u := range uses {
		add(sideMove(g, "ldr", class(u), int(u.canon)), u.save)
	}
	for _, u := range uses {
		if !u.engine {
			add(sideMove(g, "ldr", class(u), int(u.reg)), u.tmp)
		}
	}
	add(g.index["leave"], 0)
	return slots, operands, true
}
