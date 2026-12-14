// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot && msvc

// What sys_godot_amd64.s is, for an object that the linker of an engine
// built with Microsoft's compiler links (-buildmode=msvc): C's functions
// are called, and call, with the first four arguments in CX, DX, R8 and R9
// (or X0 to X3, each by where it is among them), the others on the stack
// above 32 bytes that are the called function's, and a thread's g is where
// Windows has a thread's words (GS), at the offset that the engine says.

#include "go_asm.h"
#include "go_tls.h"
#include "textflag.h"
#include "cgo/abi_amd64.h"

TEXT runtime·gohost_exit_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_exit(SB)

TEXT runtime·gohost_write_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_write(SB)

TEXT runtime·gohost_alloc_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_alloc(SB)

TEXT runtime·gohost_nanotime_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_nanotime(SB)

TEXT runtime·gohost_walltime_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_walltime(SB)

TEXT runtime·gohost_thread_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_thread(SB)

TEXT runtime·gohost_wait_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_wait(SB)

TEXT runtime·gohost_wake_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_wake(SB)

TEXT runtime·gohost_yield_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_yield(SB)

TEXT runtime·gohost_sleep_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_sleep(SB)

TEXT runtime·gohost_random_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_random(SB)

TEXT runtime·gohost_cpus_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_cpus(SB)

TEXT runtime·gohost_pagesize_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_pagesize(SB)

// hosttls sets tls_g, the offset from GS of the word of a thread that is
// the program's: rt0_go calls it, as C calls a function (the stack is
// aligned).
TEXT runtime·hosttls(SB),NOSPLIT|NOFRAME,$0
	SUBQ	$40, SP
	CALL	gohost_tls(SB)
	ADDQ	$40, SP
	MOVQ	AX, runtime·tls_g(SB)
	RET

// settls has the thread's word point at DI (m.tls, which holds g).
TEXT runtime·settls(SB),NOSPLIT|NOFRAME,$0
	MOVQ	runtime·tls_g(SB), CX
	MOVQ	DI, 0(CX)(GS)
	RET

// func osSetupTLS(mp *m)
TEXT runtime·osSetupTLS(SB),NOSPLIT,$0-8
	MOVQ	mp+0(FP), AX
	LEAQ	m_tls(AX), DI
	CALL	runtime·settls(SB)
	RET

// hostCallC is called as C calls a function, with a hostArgs: it calls the
// function with the six words.
TEXT runtime·hostCallC(SB),NOSPLIT|NOFRAME,$0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	SUBQ	$56, SP		// (the called function's 32 bytes, two words, and the stack aligned)
	MOVQ	CX, BX
	MOVQ	hostArgs_fn(BX), AX
	MOVQ	(hostArgs_a+32)(BX), CX
	MOVQ	CX, 32(SP)
	MOVQ	(hostArgs_a+40)(BX), CX
	MOVQ	CX, 40(SP)
	MOVQ	(hostArgs_a+0)(BX), CX
	MOVQ	(hostArgs_a+8)(BX), DX
	MOVQ	(hostArgs_a+16)(BX), R8
	MOVQ	(hostArgs_a+24)(BX), R9
	CALL	AX
	MOVQ	AX, hostArgs_r(BX)
	ADDQ	$56, SP
	POPQ	BX
	POPQ	BP
	RET

// threadStart is what the engine calls on a thread of newosproc, as C
// calls a function, with the thread's m: the thread ends when it returns.
// It runs on the stack that the thread has (a thread of Windows has a
// megabyte, and the system knows where its stack is).
TEXT runtime·threadStart(SB),NOSPLIT|NOFRAME,$0
	PUSH_REGS_HOST_TO_ABI0()
	MOVQ	CX, BX
	LEAQ	m_tls(BX), DI
	CALL	runtime·settls(SB)
	MOVQ	m_g0(BX), DX
	get_tls(CX)
	MOVQ	DX, g(CX)
	CALL	runtime·mstart(SB)
	XORQ	DI, DI
	CALL	runtime·settls(SB)
	POP_REGS_HOST_TO_ABI0()
	XORL	AX, AX
	RET

// godotCallC is called as C calls a function, with a gdCall: it calls the
// function with the words, each where it is among them (godotcall has a
// floating-point number among the first four also in floats, by where it
// is), and keeps what C returns.
TEXT runtime·godotCallC(SB),NOSPLIT|NOFRAME,$0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	PUSHQ	R12
	MOVQ	CX, BX
	MOVQ	gdCall_nints(BX), CX
	SUBQ	$4, CX
	JLE	registers
	// (The words after the fourth, above the called function's 32
	// bytes: an even number of them has the stack aligned.)
	MOVQ	CX, AX
	INCQ	AX
	ANDQ	$~1, AX
	SHLQ	$3, AX
	SUBQ	AX, SP
	XORL	AX, AX
stack:
	MOVQ	(gdCall_ints+32)(BX)(AX*8), R12
	MOVQ	R12, (SP)(AX*8)
	INCQ	AX
	CMPQ	AX, CX
	JLT	stack
registers:
	SUBQ	$32, SP
	MOVSD	(gdCall_floats+0)(BX), X0
	MOVSD	(gdCall_floats+8)(BX), X1
	MOVSD	(gdCall_floats+16)(BX), X2
	MOVSD	(gdCall_floats+24)(BX), X3
	MOVQ	(gdCall_ints+0)(BX), CX
	MOVQ	(gdCall_ints+8)(BX), DX
	MOVQ	(gdCall_ints+16)(BX), R8
	MOVQ	(gdCall_ints+24)(BX), R9
	MOVQ	gdCall_fn(BX), R11
	CALL	R11
	MOVQ	AX, (gdCall_r+0)(BX)
	MOVSD	X0, (gdCall_rf+0)(BX)
	LEAQ	-16(BP), SP
	POPQ	R12
	POPQ	BX
	POPQ	BP
	RET

// go_callback is what the engine calls, as C calls a function, to call
// the program: go_callback(n, frame).
TEXT go_callback(SB),NOSPLIT,$0-0
	PUSH_REGS_HOST_TO_ABI0()
	ADJSP	$0x30
	MOVQ	CX, 0x18(SP)
	MOVQ	DX, 0x20(SP)
	MOVQ	$runtime·godotCallback<ABIInternal>(SB), AX
	MOVQ	AX, 0x0(SP)	// fn
	LEAQ	0x18(SP), AX
	MOVQ	AX, 0x8(SP)	// its argument
	MOVQ	$0, 0x10(SP)	// ctxt
	CALL	runtime·cgocallback(SB)
	ADJSP	$-0x30
	POP_REGS_HOST_TO_ABI0()
	RET
