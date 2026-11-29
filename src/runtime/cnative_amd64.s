// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux

#include "go_asm.h"
#include "textflag.h"

// cNativeTramp(f *cNativeFrame), called by asmcgocall as C calls: f in
// DI, on the M's system stack. It keeps what C's callee keeps (BX, BP,
// R12-R15), moves to the native stack, puts the arguments where the
// System V convention has them and calls f.fn.
TEXT runtime·cNativeTramp(SB),NOSPLIT|NOFRAME,$0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	PUSHQ	R12
	PUSHQ	R13
	PUSHQ	R14
	PUSHQ	R15
	MOVQ	DI, R12		// the frame
	MOVQ	SP, R13		// the system stack, to return to

	// A callee of a library of dlopen's: its libc's thread pointer,
	// with the asynchronous signals blocked while it is in FS.
	CMPQ	cNativeFrame_foreign(R12), $0
	JEQ	native
	CMPQ	cNativeFrame_gofs(R12), $0
	JNE	block
	MOVQ	$0x1003, DI		// ARCH_GET_FS: the thread's libc's
	LEAQ	cNativeFrame_gofs(R12), SI
	MOVQ	$158, AX		// arch_prctl
	SYSCALL
block:
	MOVQ	$0, DI			// SIG_BLOCK
	LEAQ	cNativeFrame_sigblock(R12), SI
	LEAQ	cNativeFrame_sigold(R12), DX
	MOVQ	$8, R10
	MOVQ	$14, AX			// rt_sigprocmask
	SYSCALL
	MOVQ	$0x1002, DI		// ARCH_SET_FS
	MOVQ	cNativeFrame_tls(R12), SI
	MOVQ	$158, AX		// arch_prctl
	SYSCALL
native:

	MOVQ	cNativeFrame_stacktop(R12), AX
	TESTQ	AX, AX
	JZ	args
	MOVQ	AX, SP
args:
	// The arguments of the stack, the first at the lowest address,
	// which is 16-byte aligned at the call.
	MOVQ	cNativeFrame_nstack(R12), CX
	MOVQ	CX, AX
	SHLQ	$3, AX
	SUBQ	AX, SP
	ANDQ	$~15, SP
	MOVQ	cNativeFrame_stackp(R12), SI
	XORQ	DX, DX
copy:
	CMPQ	DX, CX
	JGE	regs
	MOVQ	(SI)(DX*8), AX
	MOVQ	AX, (SP)(DX*8)
	INCQ	DX
	JMP	copy
regs:
	MOVQ	(cNativeFrame_floats+0)(R12), X0
	MOVQ	(cNativeFrame_floats+8)(R12), X1
	MOVQ	(cNativeFrame_floats+16)(R12), X2
	MOVQ	(cNativeFrame_floats+24)(R12), X3
	MOVQ	(cNativeFrame_floats+32)(R12), X4
	MOVQ	(cNativeFrame_floats+40)(R12), X5
	MOVQ	(cNativeFrame_floats+48)(R12), X6
	MOVQ	(cNativeFrame_floats+56)(R12), X7
	MOVQ	(cNativeFrame_ints+0)(R12), DI
	MOVQ	(cNativeFrame_ints+8)(R12), SI
	MOVQ	(cNativeFrame_ints+16)(R12), DX
	MOVQ	(cNativeFrame_ints+24)(R12), CX
	MOVQ	(cNativeFrame_ints+32)(R12), R8
	MOVQ	(cNativeFrame_ints+40)(R12), R9
	MOVQ	cNativeFrame_nfloat(R12), AX
	MOVQ	cNativeFrame_fn(R12), R11
	CALL	R11
	MOVQ	AX, cNativeFrame_r0(R12)
	MOVQ	DX, cNativeFrame_r1(R12)
	MOVQ	X0, cNativeFrame_f0(R12)
	MOVQ	X1, cNativeFrame_f1(R12)

	CMPQ	cNativeFrame_foreign(R12), $0
	JEQ	done
	MOVQ	$0x1002, DI		// ARCH_SET_FS: Go's again
	MOVQ	cNativeFrame_gofs(R12), SI
	MOVQ	$158, AX
	SYSCALL
	MOVQ	$2, DI			// SIG_SETMASK
	LEAQ	cNativeFrame_sigold(R12), SI
	MOVQ	$0, DX
	MOVQ	$8, R10
	MOVQ	$14, AX
	SYSCALL
done:

	MOVQ	R13, SP
	POPQ	R15
	POPQ	R14
	POPQ	R13
	POPQ	R12
	POPQ	BX
	POPQ	BP
	RET
