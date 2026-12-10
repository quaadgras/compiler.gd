// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command thasmstat counts the shapes of the instructions of an arm64 ELF
// program, to size a fixed set of gadgets: how many gadgets cover it when
// immediates are operands, and how the count grows with the registers.
package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/arch/arm64/arm64asm"
)

var (
	immRE     = regexp.MustCompile(`#-?(0x)?[0-9a-fA-F]+(\.[0-9]+)?`)
	shiftRE   = regexp.MustCompile(`(LSL|LSR|ASR|ROR|UXT[BHWX]|SXT[BHWX]) #`)
	gpPlaceRE = regexp.MustCompile(`\b[XW]n\b`)
	fpPlaceRE = regexp.MustCompile(`\b[VFDSQBH]n\b`)
	regRE     = regexp.MustCompile(`\b([XWVFDSQBH])(\d+)\b`)
)

func main() {
	f, err := elf.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	text := f.Section(".text")
	code, _ := text.Data()
	exact := map[uint32]int{}
	imm := map[string]int{}     // every immediate an operand
	immKeep := map[string]int{} // but the amounts of shifts and extensions
	shape := map[string]int{}   // and registers by their place
	regsOf := map[string]map[string]bool{}
	total := 0
	for i := 0; i+4 <= len(code); i += 4 {
		enc := binary.LittleEndian.Uint32(code[i:])
		inst, err := arm64asm.Decode(code[i : i+4])
		if err != nil {
			continue
		}
		switch inst.Op {
		case arm64asm.B, arm64asm.BL, arm64asm.BR, arm64asm.BLR, arm64asm.RET, arm64asm.CBZ, arm64asm.CBNZ,
			arm64asm.TBZ, arm64asm.TBNZ, arm64asm.ADR, arm64asm.ADRP, arm64asm.SVC, arm64asm.BRK:
			continue
		}
		s := inst.String()
		if strings.HasPrefix(s, "B.") {
			continue
		}
		total++
		exact[enc]++
		a := immRE.ReplaceAllString(s, "#")
		imm[a]++
		// Keep shift amounts: mark them before the immediates go.
		k := shiftRE.ReplaceAllStringFunc(s, func(m string) string { return strings.TrimSuffix(m, "#") + "$" })
		k = immRE.ReplaceAllString(k, "#")
		k = strings.ReplaceAll(k, "$", "")
		k = shiftRE.ReplaceAllString(s, "$1 @")
		k = immRE.ReplaceAllString(k, "#")
		_ = a
		immKeep[k]++
		var regs []string
		sh := regRE.ReplaceAllStringFunc(a, func(m string) string {
			regs = append(regs, m)
			return m[:1] + "n"
		})
		shape[sh]++
		if regsOf[sh] == nil {
			regsOf[sh] = map[string]bool{}
		}
		regsOf[sh][strings.Join(regs, ",")] = true
	}
	fmt.Printf("%d straight-line instructions\n", total)
	fmt.Printf("%6d distinct encodings (a gadget for each today)\n", len(exact))
	fmt.Printf("%6d distinct with every immediate an operand, registers as they are\n", len(imm))
	fmt.Printf("%6d shapes (registers by place)\n", len(shape))
	cover := func(name string, m map[string]int) {
		var c []int
		for _, n := range m {
			c = append(c, n)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(c)))
		fmt.Printf("coverage by the most used (%s):", name)
		sum := 0
		for i, n := range c {
			sum += n
			switch i + 1 {
			case 256, 1024, 2048, 4096, 8192:
				fmt.Printf("  %d: %.1f%%", i+1, 100*float64(sum)/float64(total))
			}
		}
		fmt.Println()
	}
	cover("immediates as operands", imm)
	type kv struct {
		k string
		n int
	}
	var sh []kv
	for k, n := range shape {
		sh = append(sh, kv{k, n})
	}
	sort.Slice(sh, func(i, j int) bool { return sh[i].n > sh[j].n })
	// A set with every combination of registers, for the shapes that make
	// up 99% and 99.9% of the instructions.
	const regs = 24.0 // general registers that the compiler allocates
	sum, all, two := 0, 0.0, 0.0
	done99 := false
	for n, e := range sh {
		places := float64(len(gpPlaceRE.FindAllString(e.k, -1)))
		fp := float64(len(fpPlaceRE.FindAllString(e.k, -1)))
		size := 1.0
		for i := 0.0; i < places; i++ {
			size *= regs
		}
		for i := 0.0; i < fp; i++ {
			size *= 32
		}
		all += size
		if places+fp >= 3 {
			size /= regs // the result in the place of an argument
		}
		two += size
		sum += e.n
		for _, pct := range []float64{0.99, 0.999} {
			if float64(sum) >= pct*float64(total) && (pct == 0.999 || !done99) {
				if pct == 0.99 {
					done99 = true
				}
				fmt.Printf("%.1f%% of instructions: %d shapes, %.0f gadgets with every register combination, %.0f if a result of three registers is in an argument's\n", 100*pct, n+1, all, two)
				if pct == 0.999 {
					sum = -1 << 40
				}
			}
		}
	}
	fmt.Println("the most used shapes: uses, register combinations seen, shape")
	for _, e := range sh[:min(30, len(sh))] {
		fmt.Printf("%7d %5d  %s\n", e.n, len(regsOf[e.k]), e.k)
	}
}
