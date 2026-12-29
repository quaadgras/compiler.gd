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
	CMPQ	cNativeFrame_direct(R12), $0
	JEQ	syscalls
	// Go's FS in GS, where sigtramp finds it, and the libc's in FS.
	MOVQ	cNativeFrame_gofs(R12), AX
	WRGSBASEQ	AX
	MOVQ	cNativeFrame_tls(R12), AX
	WRFSBASEQ	AX
	JMP	native
syscalls:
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
	CMPQ	cNativeFrame_direct(R12), $0
	JEQ	back
	MOVQ	cNativeFrame_gofs(R12), AX
	WRFSBASEQ	AX
	JMP	done
back:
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

// cNativeCallbackEntry is where the entry points that c23NewCallback
// makes jump to, with the callback's number in R11: native code called
// them as C calls, by the System V convention. It keeps what C's callee
// keeps, puts the arguments in a cNativeCallbackFrame, gives Go's FS and
// signal mask back if the call that it is in changed them, and calls
// cgocallback with cNativeCallbackGo; then the same back, with the
// results.
//
// The frame: cgocallback's arguments at 0(SP), the callback's frame at
// 32(SP), 192 bytes, and 8 that keep the stack aligned.
TEXT runtime·cNativeCallbackEntry(SB),NOSPLIT|NOFRAME,$0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	PUSHQ	R12
	PUSHQ	R13
	PUSHQ	R14
	PUSHQ	R15
	SUBQ	$232, SP
	MOVQ	DI, (32+cNativeCallbackFrame_ints+0)(SP)
	MOVQ	SI, (32+cNativeCallbackFrame_ints+8)(SP)
	MOVQ	DX, (32+cNativeCallbackFrame_ints+16)(SP)
	MOVQ	CX, (32+cNativeCallbackFrame_ints+24)(SP)
	MOVQ	R8, (32+cNativeCallbackFrame_ints+32)(SP)
	MOVQ	R9, (32+cNativeCallbackFrame_ints+40)(SP)
	MOVQ	X0, (32+cNativeCallbackFrame_floats+0)(SP)
	MOVQ	X1, (32+cNativeCallbackFrame_floats+8)(SP)
	MOVQ	X2, (32+cNativeCallbackFrame_floats+16)(SP)
	MOVQ	X3, (32+cNativeCallbackFrame_floats+24)(SP)
	MOVQ	X4, (32+cNativeCallbackFrame_floats+32)(SP)
	MOVQ	X5, (32+cNativeCallbackFrame_floats+40)(SP)
	MOVQ	X6, (32+cNativeCallbackFrame_floats+48)(SP)
	MOVQ	X7, (32+cNativeCallbackFrame_floats+56)(SP)
	LEAQ	16(BP), AX
	MOVQ	AX, (32+cNativeCallbackFrame_stackp)(SP)
	MOVQ	R11, (32+cNativeCallbackFrame_ctxt)(SP)
	MOVQ	$0, (32+cNativeCallbackFrame_r0)(SP)
	MOVQ	$0, (32+cNativeCallbackFrame_r1)(SP)
	MOVQ	$0, (32+cNativeCallbackFrame_f0)(SP)
	MOVQ	$0, (32+cNativeCallbackFrame_f1)(SP)
	MOVQ	$0, (32+cNativeCallbackFrame_call)(SP)
	MOVQ	$0, (32+cNativeCallbackFrame_foreignFS)(SP)
	MOVQ	$0, (32+cNativeCallbackFrame_gslot)(SP)

	// The native stack that this is on, if one: the call of the
	// M's that it is in is at its top (cNativeTop.cur).
	MOVQ	SP, AX
	SUBQ	runtime·cNativeRegionLo(SB), AX
	CMPQ	AX, runtime·cNativeRegionSize(SB)
	JAE	other
	SHRQ	$const_cNativeStackShift, AX
	INCQ	AX
	SHLQ	$const_cNativeStackShift, AX
	ADDQ	runtime·cNativeRegionLo(SB), AX
	MOVQ	-8(AX), R12
	TESTQ	R12, R12
	JZ	other
	MOVQ	R12, (32+cNativeCallbackFrame_call)(SP)
	CMPQ	cNativeFrame_foreign(R12), $0
	JEQ	call
	CMPQ	cNativeFrame_direct(R12), $0
	JEQ	gofs
	MOVQ	cNativeFrame_gofs(R12), AX
	WRFSBASEQ	AX
	JMP	call
gofs:
	MOVQ	$0x1002, DI		// ARCH_SET_FS: Go's
	MOVQ	cNativeFrame_gofs(R12), SI
	MOVQ	$158, AX		// arch_prctl
	SYSCALL
	MOVQ	$2, DI			// SIG_SETMASK: as before the call
	LEAQ	cNativeFrame_sigold(R12), SI
	MOVQ	$0, DX
	MOVQ	$8, R10
	MOVQ	$14, AX			// rt_sigprocmask
	SYSCALL
	JMP	call

other:
	// A thread that native code made, which cgocallback gives an M.
	// With cgo's, its FS is its libc's, which has Go's g. Without,
	// Go's FS is the gslot of the frame until it has an M, with no g
	// in it. What GS holds is kept too, since needm clears it (minit's
	// cMInit).
	CMPB	runtime·iscgo(SB), $0
	JNE	call
	CMPB	runtime·cFSGSBase(SB), $0
	JEQ	getfs
	RDGSBASEQ	AX
	MOVQ	AX, (32+cNativeCallbackFrame_foreignGS)(SP)
getfs:
	MOVQ	$0x1003, DI		// ARCH_GET_FS
	LEAQ	(32+cNativeCallbackFrame_foreignFS)(SP), SI
	MOVQ	$158, AX
	SYSCALL
	MOVQ	$0x1002, DI		// ARCH_SET_FS: after the g
	LEAQ	(32+cNativeCallbackFrame_gslot+8)(SP), SI
	MOVQ	$158, AX
	SYSCALL

call:
	MOVQ	$runtime·cNativeCallbackGo<ABIInternal>(SB), AX
	MOVQ	AX, 0(SP)
	LEAQ	32(SP), AX
	MOVQ	AX, 8(SP)
	MOVQ	$0, 16(SP)
	CALL	runtime·cgocallback(SB)

	MOVQ	(32+cNativeCallbackFrame_foreignFS)(SP), SI
	TESTQ	SI, SI
	JZ	incall
	// The thread's own GS, by which sigtramp knows that it is no M's,
	// and then its FS, its libc's. (With nothing in GS sigtramp would
	// look for Go's g by the libc's.)
	CMPB	runtime·cFSGSBase(SB), $0
	JEQ	setfs
	MOVQ	(32+cNativeCallbackFrame_foreignGS)(SP), AX
	WRGSBASEQ	AX
setfs:
	MOVQ	$0x1002, DI		// ARCH_SET_FS
	MOVQ	$158, AX
	SYSCALL
	JMP	results
incall:
	MOVQ	(32+cNativeCallbackFrame_call)(SP), R12
	TESTQ	R12, R12
	JZ	results
	CMPQ	cNativeFrame_foreign(R12), $0
	JEQ	results
	CMPQ	cNativeFrame_direct(R12), $0
	JEQ	reblock
	MOVQ	cNativeFrame_tls(R12), AX
	WRFSBASEQ	AX
	JMP	results
reblock:
	MOVQ	$0, DI			// SIG_BLOCK
	LEAQ	cNativeFrame_sigblock(R12), SI
	MOVQ	$0, DX
	MOVQ	$8, R10
	MOVQ	$14, AX
	SYSCALL
	MOVQ	$0x1002, DI		// ARCH_SET_FS: the call's
	MOVQ	cNativeFrame_tls(R12), SI
	MOVQ	$158, AX
	SYSCALL

results:
	MOVQ	(32+cNativeCallbackFrame_r0)(SP), AX
	MOVQ	(32+cNativeCallbackFrame_r1)(SP), DX
	MOVQ	(32+cNativeCallbackFrame_f0)(SP), X0
	MOVQ	(32+cNativeCallbackFrame_f1)(SP), X1
	ADDQ	$232, SP
	POPQ	R15
	POPQ	R14
	POPQ	R13
	POPQ	R12
	POPQ	BX
	POPQ	BP
	RET
