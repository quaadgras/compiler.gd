// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux

#include "go_asm.h"
#include "textflag.h"

// cdlLaunch(ctx *cdlLaunchCtx), called as C calls (c23NativeCall): it
// keeps what C's callee keeps, and jumps to the dynamic loader with the
// initial stack. It returns, with 1, when the helper calls cdlCallback.
TEXT runtime·cdlLaunch(SB),NOSPLIT|NOFRAME,$0
	MOVQ	BX, (cdlLaunchCtx_saved+0)(DI)
	MOVQ	BP, (cdlLaunchCtx_saved+8)(DI)
	MOVQ	R12, (cdlLaunchCtx_saved+16)(DI)
	MOVQ	R13, (cdlLaunchCtx_saved+24)(DI)
	MOVQ	R14, (cdlLaunchCtx_saved+32)(DI)
	MOVQ	R15, (cdlLaunchCtx_saved+40)(DI)
	MOVQ	SP, (cdlLaunchCtx_saved+48)(DI)
	CMPQ	cdlLaunchCtx_gofs(DI), $0
	JNE	jump
	MOVQ	DI, R12
	LEAQ	cdlLaunchCtx_gofs(DI), SI
	MOVQ	$0x1003, DI		// ARCH_GET_FS: the thread's libc's
	MOVQ	$158, AX		// arch_prctl
	SYSCALL
	MOVQ	R12, DI
jump:
	MOVQ	cdlLaunchCtx_entry(DI), AX
	MOVQ	cdlLaunchCtx_sp(DI), SP
	XORL	DX, DX		// no function for atexit
	XORL	BP, BP
	JMP	AX

// cdlCallback(p **void), called as C calls by the helper's main, with
// the helper's libc's thread pointer in FS: it keeps the six pointers
// and the thread pointer, puts Go's FS back and returns from cdlLaunch.
TEXT runtime·cdlCallback(SB),NOSPLIT|NOFRAME,$0
	LEAQ	runtime·cdlCtx(SB), R8
	MOVQ	0(DI), AX
	MOVQ	AX, (cdlLaunchCtx_ptrs+0)(R8)
	MOVQ	8(DI), AX
	MOVQ	AX, (cdlLaunchCtx_ptrs+8)(R8)
	MOVQ	16(DI), AX
	MOVQ	AX, (cdlLaunchCtx_ptrs+16)(R8)
	MOVQ	24(DI), AX
	MOVQ	AX, (cdlLaunchCtx_ptrs+24)(R8)
	MOVQ	32(DI), AX
	MOVQ	AX, (cdlLaunchCtx_ptrs+32)(R8)
	MOVQ	40(DI), AX
	MOVQ	AX, (cdlLaunchCtx_ptrs+40)(R8)
	// The thread control block's first word is its address.
	MOVQ	0(FS), AX
	MOVQ	AX, cdlLaunchCtx_ftls(R8)

	MOVQ	$0x1002, DI		// ARCH_SET_FS
	MOVQ	cdlLaunchCtx_gofs(R8), SI
	MOVQ	$158, AX		// arch_prctl
	SYSCALL

	LEAQ	runtime·cdlCtx(SB), R8
	MOVQ	(cdlLaunchCtx_saved+0)(R8), BX
	MOVQ	(cdlLaunchCtx_saved+8)(R8), BP
	MOVQ	(cdlLaunchCtx_saved+16)(R8), R12
	MOVQ	(cdlLaunchCtx_saved+24)(R8), R13
	MOVQ	(cdlLaunchCtx_saved+32)(R8), R14
	MOVQ	(cdlLaunchCtx_saved+40)(R8), R15
	MOVQ	(cdlLaunchCtx_saved+48)(R8), SP
	MOVL	$1, AX
	RET
