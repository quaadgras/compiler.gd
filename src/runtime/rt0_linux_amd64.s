// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#include "textflag.h"

TEXT _rt0_amd64_linux(SB),NOSPLIT,$-8
	JMP	_rt0_amd64(SB)

TEXT _rt0_amd64_linux_lib(SB),NOSPLIT,$0
	JMP	_rt0_amd64_lib(SB)

// The entry point of a program the linker's -zdata compresses the data of.
TEXT _rt0_amd64_linux_zdata(SB),NOSPLIT|NOFRAME,$0
	XORPS	X15, X15
	XORL	R14, R14	// there is no g yet
	LEAQ	runtime·end(SB), AX
	LEAQ	runtime·text(SB), BX
	SUBQ	$32, SP		// room for the callee to spill AX and BX
	CALL	runtime·zdataStart<ABIInternal>(SB)
	XORL	AX, AX
	CALL	runtime·zdataWork<ABIInternal>(SB)
	CALL	runtime·zdataFinish<ABIInternal>(SB)
	ADDQ	$32, SP
	JMP	_rt0_amd64(SB)

// func zdataClone(top, tid, i uintptr) int
TEXT runtime·zdataClone<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	MOVQ	AX, SI		// stack
	MOVQ	BX, DX		// parent_tid
	MOVQ	BX, R10		// child_tid
	MOVQ	CX, R9		// i
	// CLONE_VM|FS|FILES|SIGHAND|THREAD|SYSVSEM|PARENT_SETTID|CHILD_CLEARTID
	MOVL	$0x350f00, DI
	XORL	R8, R8
	MOVL	$56, AX		// clone
	SYSCALL
	TESTQ	AX, AX
	JEQ	child
	RET
child:
	XORPS	X15, X15
	XORL	R14, R14
	XORL	BP, BP
	MOVQ	R9, AX
	// Not a direct call: it is not on the stack of the caller,
	// to the linker's check of the stack of nosplit functions.
	LEAQ	runtime·zdataWork<ABIInternal>(SB), BX
	CALL	BX
	XORL	DI, DI
	MOVL	$60, AX		// exit
	SYSCALL
	INT	$3
