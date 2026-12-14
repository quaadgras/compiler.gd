// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot && !thasm

#include "go_asm.h"
#include "textflag.h"
#include "cgo/abi_arm64.h"

// The engine's functions (os_godot_native.go), for their addresses.
TEXT runtime·gohost_exit_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_exit(SB)

TEXT runtime·gohost_write_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_write(SB)

TEXT runtime·gohost_alloc_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_alloc(SB)

TEXT runtime·gohost_nanotime_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_nanotime(SB)

TEXT runtime·gohost_walltime_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_walltime(SB)

TEXT runtime·gohost_thread_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_thread(SB)

TEXT runtime·gohost_wait_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_wait(SB)

TEXT runtime·gohost_wake_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_wake(SB)

TEXT runtime·gohost_yield_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_yield(SB)

TEXT runtime·gohost_sleep_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_sleep(SB)

TEXT runtime·gohost_random_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_random(SB)

TEXT runtime·gohost_cpus_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_cpus(SB)

TEXT runtime·gohost_pagesize_addr(SB),NOSPLIT|NOFRAME,$0
	B	gohost_pagesize(SB)

// hostCallC is called as C calls a function, with a hostArgs: it calls
// the function with its six arguments, as C does, and keeps the result.
TEXT runtime·hostCallC(SB),NOSPLIT,$16
	MOVD	R19, 8(RSP)
	MOVD	R0, R19
	MOVD	hostArgs_fn(R19), R9
	MOVD	(hostArgs_a+0)(R19), R0
	MOVD	(hostArgs_a+8)(R19), R1
	MOVD	(hostArgs_a+16)(R19), R2
	MOVD	(hostArgs_a+24)(R19), R3
	MOVD	(hostArgs_a+32)(R19), R4
	MOVD	(hostArgs_a+40)(R19), R5
	BL	(R9)
	MOVD	R0, hostArgs_r(R19)
	MOVD	8(RSP), R19
	RET

// threadStart is what the engine calls on a thread of newosproc, as C
// calls a function, with the thread's m: the thread ends when it returns.
TEXT runtime·threadStart(SB),NOSPLIT,$160
	SAVE_R19_TO_R28(8)
	SAVE_F8_TO_F15(88)
	MOVD	m_g0(R0), g
	BL	runtime·hosttp(SB)
	BL	runtime·save_g(SB)
	// The thread runs on the stack that newosproc made for it, which
	// keeps where the engine's is.
	MOVD	g_m(g), R1
	MOVD	(m_mOS+mOS_stackTop)(R1), R1
	SUB	$16, R1
	MOVD	RSP, R2
	MOVD	R2, 0(R1)
	MOVD	R1, RSP
	BL	runtime·mstart(SB)
	MOVD	8(RSP), R1
	MOVD	0(RSP), R2
	MOVD	R2, RSP
	// (Off the stack, which is the next thread's from here.)
	MOVD	$1, R2
	MOVD	R2, 0(R1)
	RESTORE_R19_TO_R28(8)
	RESTORE_F8_TO_F15(88)
	MOVD	$0, R0
	RET

// godotCallC is called as C calls a function, with a gdCall: it calls the
// function with the words in C's registers for integers (the ones after
// the eighth on the stack) and the numbers in those for floating-point,
// and keeps what C returns in registers of each.
TEXT runtime·godotCallC(SB),NOSPLIT|NOFRAME,$0
	STP.W	(R29, R30), -32(RSP)
	MOVD	RSP, R29
	MOVD	R19, 16(RSP)
	MOVD	R0, R19
	// The words after the eighth, on a stack that is aligned for the
	// call.
	MOVD	gdCall_nints(R19), R10
	SUBS	$8, R10, R10
	BLE	registers
	ADD	$1, R10, R11
	AND	$~1, R11
	MOVD	RSP, R12
	SUB	R11<<3, R12
	MOVD	R12, RSP
	ADD	$(gdCall_ints+64), R19, R13
	MOVD	$0, R14
stack:
	MOVD	(R13)(R14<<3), R15
	MOVD	R15, (R12)(R14<<3)
	ADD	$1, R14
	CMP	R10, R14
	BLT	stack
registers:
	FMOVD	(gdCall_floats+0)(R19), F0
	FMOVD	(gdCall_floats+8)(R19), F1
	FMOVD	(gdCall_floats+16)(R19), F2
	FMOVD	(gdCall_floats+24)(R19), F3
	FMOVD	(gdCall_floats+32)(R19), F4
	FMOVD	(gdCall_floats+40)(R19), F5
	FMOVD	(gdCall_floats+48)(R19), F6
	FMOVD	(gdCall_floats+56)(R19), F7
	MOVD	(gdCall_ints+0)(R19), R0
	MOVD	(gdCall_ints+8)(R19), R1
	MOVD	(gdCall_ints+16)(R19), R2
	MOVD	(gdCall_ints+24)(R19), R3
	MOVD	(gdCall_ints+32)(R19), R4
	MOVD	(gdCall_ints+40)(R19), R5
	MOVD	(gdCall_ints+48)(R19), R6
	MOVD	(gdCall_ints+56)(R19), R7
	MOVD	gdCall_fn(R19), R9
	BL	(R9)
	MOVD	R0, (gdCall_r+0)(R19)
	MOVD	R1, (gdCall_r+8)(R19)
	FMOVD	F0, (gdCall_rf+0)(R19)
	FMOVD	F1, (gdCall_rf+8)(R19)
	FMOVD	F2, (gdCall_rf+16)(R19)
	FMOVD	F3, (gdCall_rf+24)(R19)
	MOVD	R29, RSP
	MOVD	16(RSP), R19
	LDP.P	32(RSP), (R29, R30)
	RET

// go_callback is what the engine calls a function of the program's by, as
// C calls a function: go_callback(n, frame), with the number that
// syscall.NewCallback gave and the function's argument (for a function of
// syscall.NewCallbackWords: six words, the first of which is the result
// after it). It is called on any thread, in a call of the engine's by the
// program or not.
TEXT go_callback(SB),NOSPLIT|NOFRAME,$0
	SUB	$(8*26), RSP
	MOVD	R0, (8*24)(RSP)
	MOVD	R1, (8*25)(RSP)
	SAVE_R19_TO_R28(8*4)
	SAVE_F8_TO_F15(8*14)
	STP	(R29, R30), (8*22)(RSP)
	MOVD	$runtime·godotCallback<ABIInternal>(SB), R0
	MOVD	R0, (8*1)(RSP)	// fn
	ADD	$(8*24), RSP, R0
	MOVD	R0, (8*2)(RSP)	// its argument
	MOVD	$0, (8*3)(RSP)	// ctxt
	BL	runtime·hosttp(SB)
	BL	runtime·load_g(SB)
	BL	runtime·cgocallback(SB)
	RESTORE_R19_TO_R28(8*4)
	RESTORE_F8_TO_F15(8*14)
	LDP	(8*22)(RSP), (R29, R30)
	ADD	$(8*26), RSP
	RET

// hosttp has the thread's register for where its own variables are
// (TPIDR_EL0, which g is found from: tls_arm64.s) be that, on a system
// whose threads do not have it so (gohost_tp), once for a thread: it is
// called as C calls a function, at each way into the program that a
// thread has.
TEXT runtime·hosttp(SB),NOSPLIT,$16
	WORD	$0xd53bd040	// MRS TPIDR_EL0, R0
	CBNZ	R0, done
	BL	gohost_tp(SB)
	CBZ	R0, done
	WORD	$0xd51bd040	// MSR R0, TPIDR_EL0
done:
	RET
