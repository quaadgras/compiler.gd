// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

#include "go_asm.h"
#include "go_tls.h"
#include "textflag.h"
#include "cgo/abi_amd64.h"

// The engine's functions (os_godot_native.go), for their addresses.
TEXT runtime·gohost_exit_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_exit(SB)

TEXT runtime·gohost_write_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_write(SB)

TEXT runtime·gohost_map_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_map(SB)

TEXT runtime·gohost_unmap_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_unmap(SB)

TEXT runtime·gohost_protect_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_protect(SB)

TEXT runtime·gohost_discard_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_discard(SB)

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

TEXT runtime·gohost_reserve_addr(SB),NOSPLIT|NOFRAME,$0
	JMP	gohost_reserve(SB)

// hostCallC is called as C calls a function, with a hostArgs: it calls
// the function with its six arguments, as C does, and keeps the result.
TEXT runtime·hostCallC(SB),NOSPLIT|NOFRAME,$0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	SUBQ	$8, SP		// (the stack is aligned for the call)
	MOVQ	DI, BX
	MOVQ	hostArgs_fn(BX), AX
	MOVQ	(hostArgs_a+0)(BX), DI
	MOVQ	(hostArgs_a+8)(BX), SI
	MOVQ	(hostArgs_a+16)(BX), DX
	MOVQ	(hostArgs_a+24)(BX), CX
	MOVQ	(hostArgs_a+32)(BX), R8
	MOVQ	(hostArgs_a+40)(BX), R9
	CALL	AX
	MOVQ	AX, hostArgs_r(BX)
	ADDQ	$8, SP
	POPQ	BX
	POPQ	BP
	RET

// threadStart is what the engine calls on a thread of newosproc, as C
// calls a function, with the thread's m: the thread ends when it returns.
TEXT runtime·threadStart(SB),NOSPLIT|NOFRAME,$0
	PUSH_REGS_HOST_TO_ABI0()
	MOVQ	m_g0(DI), DX
	get_tls(BX)
	MOVQ	DX, g(BX)
	CALL	runtime·mstart(SB)
	POP_REGS_HOST_TO_ABI0()
	XORL	AX, AX
	RET

// settls is not called: a thread has the TLS that the engine's C has.
TEXT runtime·settls(SB),NOSPLIT|NOFRAME,$0
	RET

// godotCallC is called as C calls a function, with a gdCall: it calls the
// function with the words in C's registers for integers (the ones after
// the sixth on the stack) and the numbers in those for floating-point,
// and keeps what C returns in registers of each.
TEXT runtime·godotCallC(SB),NOSPLIT|NOFRAME,$0
	PUSHQ	BP
	MOVQ	SP, BP
	PUSHQ	BX
	PUSHQ	R12
	MOVQ	DI, BX
	// The words after the sixth, the last first, on a stack that is
	// aligned for the call.
	MOVQ	gdCall_nints(BX), CX
	SUBQ	$6, CX
	JLE	registers
	MOVQ	CX, AX
	INCQ	AX
	ANDQ	$~1, AX
	SHLQ	$3, AX
	SUBQ	AX, SP
	XORL	AX, AX
stack:
	MOVQ	(gdCall_ints+48)(BX)(AX*8), R12
	MOVQ	R12, (SP)(AX*8)
	INCQ	AX
	CMPQ	AX, CX
	JLT	stack
registers:
	MOVSD	(gdCall_floats+0)(BX), X0
	MOVSD	(gdCall_floats+8)(BX), X1
	MOVSD	(gdCall_floats+16)(BX), X2
	MOVSD	(gdCall_floats+24)(BX), X3
	MOVSD	(gdCall_floats+32)(BX), X4
	MOVSD	(gdCall_floats+40)(BX), X5
	MOVSD	(gdCall_floats+48)(BX), X6
	MOVSD	(gdCall_floats+56)(BX), X7
	MOVQ	(gdCall_ints+0)(BX), DI
	MOVQ	(gdCall_ints+8)(BX), SI
	MOVQ	(gdCall_ints+16)(BX), DX
	MOVQ	(gdCall_ints+24)(BX), CX
	MOVQ	(gdCall_ints+32)(BX), R8
	MOVQ	(gdCall_ints+40)(BX), R9
	MOVQ	gdCall_fn(BX), R11
	MOVL	$8, AX		// (for a function of any number of arguments)
	CALL	R11
	MOVQ	AX, (gdCall_r+0)(BX)
	MOVQ	DX, (gdCall_r+8)(BX)
	MOVSD	X0, (gdCall_rf+0)(BX)
	MOVSD	X1, (gdCall_rf+8)(BX)
	LEAQ	-16(BP), SP
	POPQ	R12
	POPQ	BX
	POPQ	BP
	RET

// go_callback is what the engine calls a function of the program's by, as
// C calls a function: go_callback(n, frame), with the number that
// syscall.NewCallback gave and the function's argument (for a function of
// syscall.NewCallbackWords: six words, the first of which is the result
// after it). It is called on any thread, in a call of the engine's by the
// program or not.
TEXT go_callback(SB),NOSPLIT,$0-0
	PUSH_REGS_HOST_TO_ABI0()
	ADJSP	$0x28
	MOVQ	DI, 0x18(SP)
	MOVQ	SI, 0x20(SP)
	MOVQ	$runtime·godotCallback<ABIInternal>(SB), AX
	MOVQ	AX, 0x0(SP)	// fn
	LEAQ	0x18(SP), AX
	MOVQ	AX, 0x8(SP)	// its argument
	MOVQ	$0, 0x10(SP)	// ctxt
	CALL	runtime·cgocallback(SB)
	ADJSP	$-0x28
	POP_REGS_HOST_TO_ABI0()
	RET
