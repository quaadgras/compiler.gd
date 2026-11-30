// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#include "textflag.h"
#include "cgo/abi_amd64.h"

TEXT _rt0_amd64_darwin(SB),NOSPLIT,$-8
	JMP	_rt0_amd64(SB)

// When linking with -shared, this symbol is called when the shared library
// is loaded.
TEXT _rt0_amd64_darwin_lib(SB),NOSPLIT,$0
	JMP	_rt0_amd64_lib(SB)

// The entry point of a program the linker's -zdata compresses the data of.
TEXT _rt0_amd64_darwin_zdata(SB),NOSPLIT|NOFRAME,$0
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

TEXT runtime·zdataThread(SB),NOSPLIT|NOFRAME,$0
	PUSH_REGS_HOST_TO_ABI0()
	SUBQ	$16, SP		// room for the callee to spill AX
	MOVQ	DI, AX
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
	MOVQ	DI, DX		// a3
	MOVQ	BX, DI		// a1
	MOVQ	SI, R10		// a4
	MOVQ	CX, SI		// a2
	MOVQ	R10, CX
	// a5 and a6 are in R8 and R9.
	MOVQ	AX, R11
	XORL	AX, AX
	CALL	R11
	XORPS	X15, X15
	MOVQ	BP, SP
	POPQ	BP
	RET

TEXT runtime·zdata_sysctl(SB),NOSPLIT|NOFRAME,$0
	JMP	libc_sysctl(SB)

TEXT runtime·zdata_pthread_create(SB),NOSPLIT|NOFRAME,$0
	JMP	libc_pthread_create(SB)

TEXT runtime·zdata_pthread_join(SB),NOSPLIT|NOFRAME,$0
	JMP	libc_pthread_join(SB)

TEXT runtime·zdata_mprotect(SB),NOSPLIT|NOFRAME,$0
	JMP	libc_mprotect(SB)

TEXT runtime·zdata_exit(SB),NOSPLIT|NOFRAME,$0
	JMP	libc_exit(SB)
