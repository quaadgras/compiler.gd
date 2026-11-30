// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#include "go_asm.h"
#include "go_tls.h"
#include "textflag.h"
#include "cgo/abi_amd64.h"

TEXT _rt0_amd64_windows(SB),NOSPLIT,$0
	JMP	_rt0_amd64(SB)

// When building with -buildmode=(c-shared or c-archive), this
// symbol is called.
TEXT _rt0_amd64_windows_lib(SB),NOSPLIT,$0
	JMP	_rt0_amd64_lib(SB)

// The entry point of a program the linker's -zdata compresses the data of.
TEXT _rt0_amd64_windows_zdata(SB),NOSPLIT|NOFRAME,$0
	XORPS	X15, X15
	XORL	R14, R14	// there is no g yet
	LEAQ	runtime·end(SB), AX
	LEAQ	runtime·text(SB), BX
	SUBQ	$40, SP		// room for the callee to spill AX and BX
	CALL	runtime·zdataStart<ABIInternal>(SB)
	XORL	AX, AX
	CALL	runtime·zdataWork<ABIInternal>(SB)
	CALL	runtime·zdataFinish<ABIInternal>(SB)
	ADDQ	$40, SP
	JMP	_rt0_amd64(SB)

TEXT runtime·zdataThread(SB),NOSPLIT|NOFRAME,$0
	PUSH_REGS_HOST_TO_ABI0()
	SUBQ	$16, SP		// room for the callee to spill AX
	MOVQ	CX, AX
	XORPS	X15, X15
	XORL	R14, R14
	// Not a direct call: it is not on the stack of the caller of
	// zdataSpawn, to the linker's check of the stack of nosplit functions.
	LEAQ	runtime·zdataWork<ABIInternal>(SB), BX
	CALL	BX
	ADDQ	$16, SP
	POP_REGS_HOST_TO_ABI0()
	XORL	AX, AX
	RET

// func zdataCall(fn, a1, a2, a3, a4, a5, a6 uintptr) uintptr
TEXT runtime·zdataCall<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	PUSHQ	BP
	MOVQ	SP, BP
	SUBQ	$64, SP
	ANDQ	$~15, SP
	MOVQ	R8, 32(SP)	// a5
	MOVQ	R9, 40(SP)	// a6
	MOVQ	SI, R9		// a4
	MOVQ	DI, R8		// a3
	MOVQ	CX, DX		// a2
	MOVQ	BX, CX		// a1
	CALL	AX
	XORPS	X15, X15
	MOVQ	BP, SP
	POPQ	BP
	RET
