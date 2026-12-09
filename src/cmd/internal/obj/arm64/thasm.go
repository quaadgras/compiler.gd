// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package arm64

import (
	"cmd/internal/obj"
	"strings"
)

// GOARCH=thasm is arm64's code for an engine that has a gadget for each
// instruction: one for every combination of its registers. So that the
// engine's gadgets are not too many, a function's instructions are
// restricted here, before they are assembled:
//
//   - the result of an operation of two registers is in one of the two
//     (as on x86): the first is moved to the result's register when it is
//     in neither;
//   - a pair of registers is loaded or stored by the stack pointer alone:
//     a pair by another register is two loads or stores;
//   - a multiplication that is added or subtracted is a multiplication
//     into the assembler's register and an addition or subtraction;
//   - a load or store by two registers (a base and an index) has their sum
//     in the assembler's register (REGTMP) when its three registers differ,
//     as a compare and swap has the value compared.
//
// It is the last step of preprocess, so that what preprocess adds (the
// frame's code) is restricted too.
func thasmRestrict(c *ctxt7) {
	gp := func(r int16) bool { return r >= REG_R0 && r <= REG_R30 }
	fp := func(r int16) bool { return r >= REG_F0 && r <= REG_F31 }
	for p := c.cursym.Func().Text; p != nil; p = p.Link {
		switch p.As {
		case ALDP, ALDPW, ALDPSW, AFLDPD, AFLDPS, AFLDPQ, ASTP, ASTPW, AFSTPD, AFSTPS, AFSTPQ:
			p = thasmPair(c, p)
			continue
		case ACSEL, ACSELW, ACSINC, ACSINCW, ACSINV, ACSINVW, ACSNEG, ACSNEGW, AFCSELD, AFCSELS:
			// OP cond, arg, from3, to: as the operations of two registers.
			from3 := p.GetFrom3()
			if from3 == nil || from3.Type != obj.TYPE_REG || p.To.Type != obj.TYPE_REG || p.Reg == 0 || p.To.Reg == p.Reg || p.To.Reg == from3.Reg {
				continue
			}
			move := AMOVD
			if p.As == AFCSELD || p.As == AFCSELS {
				move = AFMOVD
			}
			arg := p.Reg
			q := obj.Appendp(p, c.newprog)
			q.As, q.From, q.Reg, q.To, q.Pos = p.As, p.From, p.To.Reg, p.To, p.Pos
			q.AddRestSource(*from3)
			p.As, p.Reg, p.RestArgs = move, 0, nil
			p.From = obj.Addr{Type: obj.TYPE_REG, Reg: arg}
			p = q
			continue
		}
		switch p.As {
		case AMADD, AMADDW, AMSUB, AMSUBW:
			// OP Rm, Ra, Rn, Rd (Ra + or - Rn*Rm): MUL Rm, Rn, REGTMP; MOVD Ra, Rd; ADD or SUB REGTMP, Rd, Rd.
			from3 := p.GetFrom3()
			if from3 == nil || from3.Type != obj.TYPE_REG || p.From.Type != obj.TYPE_REG || p.To.Type != obj.TYPE_REG || !gp(p.Reg) {
				continue
			}
			mul, op := AMUL, AADD
			switch p.As {
			case AMADDW:
				mul, op = AMULW, AADDW
			case AMSUB:
				op = ASUB
			case AMSUBW:
				mul, op = AMULW, ASUBW
			}
			ra, rd, pos := p.Reg, p.To.Reg, p.Pos
			p.As, p.Reg, p.RestArgs = mul, from3.Reg, nil
			p.To = obj.Addr{Type: obj.TYPE_REG, Reg: REGTMP}
			if rd != ra {
				p = obj.Appendp(p, c.newprog)
				p.As, p.Pos = AMOVD, pos
				p.From = obj.Addr{Type: obj.TYPE_REG, Reg: ra}
				p.To = obj.Addr{Type: obj.TYPE_REG, Reg: rd}
			}
			p = obj.Appendp(p, c.newprog)
			p.As, p.Pos, p.Reg = op, pos, rd
			p.From = obj.Addr{Type: obj.TYPE_REG, Reg: REGTMP}
			p.To = obj.Addr{Type: obj.TYPE_REG, Reg: rd}
			continue
		}
		if q := thasmIndexed(c, p, gp, fp); q != nil {
			p = q
			continue
		}
		if q := thasmAtomic(c, p, gp); q != nil {
			p = q
			continue
		}
		if p.To.Type != obj.TYPE_REG || p.Reg == 0 || p.GetFrom3() != nil || len(p.RestArgs) != 0 || p.RegTo2 != 0 || p.Scond != 0 {
			continue
		}
		var from int16
		switch p.From.Type {
		case obj.TYPE_REG:
			from = p.From.Reg
		case obj.TYPE_SHIFT:
			from = REG_R0 + int16(p.From.Offset>>16&31)
		default:
			continue
		}
		to, arg := p.To.Reg, p.Reg
		if to == arg || to == from {
			continue
		}
		move := AMOVD
		switch {
		case gp(from) && gp(arg) && gp(to):
		case p.From.Type == obj.TYPE_REG && fp(from) && fp(arg) && fp(to):
			move = AFMOVD
		default:
			continue
		}
		// OP from, arg, to is MOVD arg, to; OP from, to, to.
		q := obj.Appendp(p, c.newprog)
		q.As, q.From, q.Reg, q.To, q.Pos = p.As, p.From, to, p.To, p.Pos
		p.As, p.Reg = move, 0
		p.From = obj.Addr{Type: obj.TYPE_REG, Reg: arg}
		p = q
	}
}

// thasmPair makes two loads or stores of a pair that is not by the stack
// pointer, and returns the last instruction of them.
func thasmPair(c *ctxt7, p *obj.Prog) *obj.Prog {
	load := p.From.Type == obj.TYPE_MEM
	mem := &p.To
	regs := &p.From
	if load {
		mem, regs = &p.From, &p.To
	}
	global := mem.Name == obj.NAME_EXTERN || mem.Name == obj.NAME_STATIC
	if mem.Type != obj.TYPE_MEM || regs.Type != obj.TYPE_REGREG || mem.Index != 0 ||
		!global && (mem.Name != obj.NAME_NONE || mem.Reg == REGSP || mem.Reg == 0) {
		return p
	}
	where := *mem
	var move obj.As
	var size int64
	switch p.As {
	case ALDP, ASTP:
		move, size = AMOVD, 8
	case ALDPW:
		move, size = AMOVWU, 4
	case ASTPW, ALDPSW:
		move, size = AMOVW, 4
	case AFLDPD, AFSTPD:
		move, size = AFMOVD, 8
	case AFLDPS, AFSTPS:
		move, size = AFMOVS, 4
	case AFLDPQ, AFSTPQ:
		move, size = AFMOVQ, 16
	}
	base, offset := mem.Reg, mem.Offset
	first, second := regs.Reg, int16(regs.Offset)
	scond := p.Scond
	if scond&^(C_XPRE|C_XPOST) != 0 || global && scond != 0 {
		return p
	}
	// The instructions, of which p is the first.
	q := p
	started := false
	next := func() *obj.Prog {
		if started {
			q = obj.Appendp(q, c.newprog)
			q.Pos = p.Pos
		}
		started = true
		*q = obj.Prog{Ctxt: q.Ctxt, Link: q.Link, Pos: p.Pos, Pc: q.Pc, Mark: q.Mark}
		return q
	}
	adjust := func() {
		a := next()
		a.As = AADD
		a.From = obj.Addr{Type: obj.TYPE_CONST, Offset: offset}
		a.To = obj.Addr{Type: obj.TYPE_REG, Reg: base}
	}
	one := func(reg int16, off int64) {
		a := next()
		a.As = move
		m := where
		m.Offset = off
		r := obj.Addr{Type: obj.TYPE_REG, Reg: reg}
		if load {
			a.From, a.To = m, r
		} else {
			a.From, a.To = r, m
		}
	}
	at := offset
	if scond != 0 {
		at = 0 // the register is moved before or after
	}
	if scond&C_XPRE != 0 {
		adjust()
	}
	if load && first == base {
		one(second, at+size)
		one(first, at)
	} else {
		one(first, at)
		one(second, at+size)
	}
	if scond&C_XPOST != 0 {
		adjust()
	}
	return q
}

// thasmIndexed makes an addition and a load or store of a load or store by
// two registers, when its three registers differ, and returns the last
// instruction of them.
func thasmIndexed(c *ctxt7, p *obj.Prog, gp, fp func(int16) bool) *obj.Prog {
	mem, reg := &p.From, &p.To
	if mem.Type != obj.TYPE_MEM {
		mem, reg = &p.To, &p.From
	}
	if mem.Type != obj.TYPE_MEM || mem.Index == 0 || mem.Name != obj.NAME_NONE || reg.Type != obj.TYPE_REG || p.Reg != 0 || p.RegTo2 != 0 || p.Scond != 0 || p.GetFrom3() != nil {
		return nil
	}
	var index int16
	var shift int64
	switch {
	case gp(mem.Index):
		index = mem.Index
	case mem.Index >= REG_LSL && mem.Index < REG_ARNG:
		index, shift = REG_R0+mem.Index&31, int64(mem.Index>>5&7)
	default:
		return nil
	}
	base := mem.Reg
	if !gp(base) || !gp(index) || base == index || base == REGTMP || index == REGTMP {
		return nil
	}
	if gp(reg.Reg) && (reg.Reg == base || reg.Reg == index) || !gp(reg.Reg) && !fp(reg.Reg) {
		return nil
	}
	// OP (base)(index<<shift): ADD index<<shift, base, REGTMP; OP (REGTMP).
	q := obj.Appendp(p, c.newprog)
	q.As, q.From, q.To, q.Pos = p.As, p.From, p.To, p.Pos
	at := &q.From
	if at.Type != obj.TYPE_MEM {
		at = &q.To
	}
	*at = obj.Addr{Type: obj.TYPE_MEM, Reg: REGTMP}
	p.As, p.Reg = AADD, base
	p.From = obj.Addr{Type: obj.TYPE_SHIFT, Offset: int64(index&31)<<16 | shift<<10}
	p.To = obj.Addr{Type: obj.TYPE_REG, Reg: REGTMP}
	return q
}

// thasmAtomic restricts the atomic instructions of three registers (OP
// Rs, (Rn), Rt), and returns the last instruction it makes of one.
func thasmAtomic(c *ctxt7, p *obj.Prog, gp func(int16) bool) *obj.Prog {
	if p.From.Type != obj.TYPE_REG || p.To.Type != obj.TYPE_MEM || !gp(p.From.Reg) || !gp(p.RegTo2) || !gp(p.To.Reg) || p.Reg != 0 {
		return nil
	}
	rs, rn, rt := p.From.Reg, p.To.Reg, p.RegTo2
	if rs == rt || rs == rn || rt == rn || rs == REGTMP || rn == REGTMP || rt == REGTMP {
		return nil
	}
	name := p.As.String()
	switch {
	case strings.HasPrefix(name, "CAS"):
		// The value compared, and then the value there was, is in
		// REGTMP: MOVD Rs, REGTMP; CAS REGTMP, (Rn), Rt; MOVD REGTMP, Rs.
		op := obj.Appendp(p, c.newprog)
		op.As, op.From, op.To, op.RegTo2, op.Pos = p.As, obj.Addr{Type: obj.TYPE_REG, Reg: REGTMP}, p.To, rt, p.Pos
		back := obj.Appendp(op, c.newprog)
		back.As, back.Pos = AMOVD, p.Pos
		back.From = obj.Addr{Type: obj.TYPE_REG, Reg: REGTMP}
		back.To = obj.Addr{Type: obj.TYPE_REG, Reg: rs}
		p.As, p.RegTo2 = AMOVD, 0
		p.To = obj.Addr{Type: obj.TYPE_REG, Reg: REGTMP}
		return back
	case strings.HasPrefix(name, "SWP") || strings.HasPrefix(name, "LDADD") || strings.HasPrefix(name, "LDCLR") ||
		strings.HasPrefix(name, "LDOR") || strings.HasPrefix(name, "LDEOR"):
		// The argument is in the result's register: MOVD Rs, Rt; OP Rt, (Rn), Rt.
		op := obj.Appendp(p, c.newprog)
		op.As, op.From, op.To, op.RegTo2, op.Pos = p.As, obj.Addr{Type: obj.TYPE_REG, Reg: rt}, p.To, rt, p.Pos
		p.As, p.RegTo2 = AMOVD, 0
		p.To = obj.Addr{Type: obj.TYPE_REG, Reg: rt}
		return op
	}
	return nil
}
