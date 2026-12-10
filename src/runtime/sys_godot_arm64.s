// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build thasm

#include "go_asm.h"
#include "go_tls.h"
#include "textflag.h"
#include "funcdata.h"

// The engine's functions (os_godot.go) are called as C functions are:
// the arguments and the result are where Go has them (R0 to R7, R0), and
// a C function keeps what Go needs kept (g, the frame pointer).
TEXT runtime·hostExit<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$16
	RET

TEXT runtime·hostWrite<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$17
	RET

TEXT runtime·hostMap<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$18
	RET

TEXT runtime·hostUnmap<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$19
	RET

TEXT runtime·hostProtect<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$20
	RET

TEXT runtime·hostDiscard<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$21
	RET

TEXT runtime·hostNanotime<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$22
	RET

TEXT runtime·hostWalltime<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$23
	RET

TEXT runtime·hostThread<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$24
	RET

TEXT runtime·hostWait<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$26
	RET

TEXT runtime·hostWake<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$27
	RET

TEXT runtime·hostYield<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$28
	RET

TEXT runtime·hostSleep<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$29
	RET

TEXT runtime·hostRandom<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$30
	RET

TEXT runtime·hostCPUs<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$31
	RET

TEXT runtime·hostPageSize<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$32
	RET

TEXT runtime·hostSignals<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$33
	RET

TEXT runtime·hostSigstack<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$34
	RET

TEXT runtime·hostSelf<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$36
	RET

TEXT runtime·hostInterrupt<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$37
	RET

// The engine's call of a signal: R0 is its record, the stack is the
// thread's gsignal's, and g is that of the code the signal is of.
TEXT runtime·sigEntry(SB),NOSPLIT|TOPFRAME,$16
	MOVD	R0, 8(RSP)
	MOVD	R0, 16(RSP)
	BL	runtime·sigHandler(SB)
	MOVD	16(RSP), R0
	SVC	$35
	JMP	0(PC)

TEXT runtime·hostCallbacks<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$38
	RET

TEXT runtime·hostClaims<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$41
	RET

TEXT runtime·hostClaimDone<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$42
	RET

TEXT runtime·hostClaimed<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$43
	RET

// godotClaimed is where the engine has the program go on after a call of
// a //gd:unsafe function during which the goroutine was made one that is
// in a system call (godotClaim, or callbackEntry): in the function, after
// its call, with the results in their registers and the function's return
// address in LR. The system call ends here (godotLeave), and the function
// returns.
TEXT runtime·godotClaimed(SB),NOSPLIT|NOFRAME,$0
	// (As the function does: the stack may have moved.)
	MOVD	(g_stack+stack_hi)(g), R20
	SUB	R19, R20, R20
	MOVD	R20, RSP
	SUB	$8, RSP, R29
	B	runtime·godotClaimed1(SB)

TEXT runtime·godotClaimed1(SB),NOSPLIT,$56-0
	NO_LOCAL_POINTERS
	MOVD	R0, 8(RSP)
	MOVD	R1, 16(RSP)
	FMOVD	F0, 24(RSP)
	FMOVD	F1, 32(RSP)
	FMOVD	F2, 40(RSP)
	FMOVD	F3, 48(RSP)
	BL	runtime·godotLeave<ABIInternal>(SB)
	MOVD	8(RSP), R0
	MOVD	16(RSP), R1
	FMOVD	24(RSP), F0
	FMOVD	32(RSP), F1
	FMOVD	40(RSP), F2
	FMOVD	48(RSP), F3
	RET

TEXT runtime·hostEager<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$45
	RET

// godotEager is where the engine has the program go on in place of a call
// of a //gd:unsafe function, while every such call is a system call from
// its start (hostEager): in the function, at its call, with the arguments
// in their registers. The system call starts here (godotEnter), and the
// engine makes the call (SVC $44), which returns to godotClaimed.
TEXT runtime·godotEager(SB),NOSPLIT|NOFRAME,$0
	// (The word under the function's stack pointer is its caller's frame
	// pointer's: it is left as it is.)
	SUB	$224, RSP
	MOVD	R30, 0(RSP)
	MOVD	R0, 8(RSP)
	MOVD	R1, 16(RSP)
	MOVD	R2, 24(RSP)
	MOVD	R3, 32(RSP)
	MOVD	R4, 40(RSP)
	MOVD	R5, 48(RSP)
	MOVD	R6, 56(RSP)
	MOVD	R7, 64(RSP)
	MOVD	R8, 72(RSP)
	MOVD	R9, 80(RSP)
	MOVD	R10, 88(RSP)
	MOVD	R11, 96(RSP)
	MOVD	R12, 104(RSP)
	MOVD	R13, 112(RSP)
	MOVD	R14, 120(RSP)
	MOVD	R15, 128(RSP)
	FMOVD	F0, 136(RSP)
	FMOVD	F1, 144(RSP)
	FMOVD	F2, 152(RSP)
	FMOVD	F3, 160(RSP)
	FMOVD	F4, 168(RSP)
	FMOVD	F5, 176(RSP)
	FMOVD	F6, 184(RSP)
	FMOVD	F7, 192(RSP)
	MOVD	R19, 200(RSP)
	MOVD	R30, R0
	ADD	$224, RSP, R1
	BL	runtime·godotEnter<ABIInternal>(SB)
	MOVD	0(RSP), R30
	MOVD	8(RSP), R0
	MOVD	16(RSP), R1
	MOVD	24(RSP), R2
	MOVD	32(RSP), R3
	MOVD	40(RSP), R4
	MOVD	48(RSP), R5
	MOVD	56(RSP), R6
	MOVD	64(RSP), R7
	MOVD	72(RSP), R8
	MOVD	80(RSP), R9
	MOVD	88(RSP), R10
	MOVD	96(RSP), R11
	MOVD	104(RSP), R12
	MOVD	112(RSP), R13
	MOVD	120(RSP), R14
	MOVD	128(RSP), R15
	FMOVD	136(RSP), F0
	FMOVD	144(RSP), F1
	FMOVD	152(RSP), F2
	FMOVD	160(RSP), F3
	FMOVD	168(RSP), F4
	FMOVD	176(RSP), F5
	FMOVD	184(RSP), F6
	FMOVD	192(RSP), F7
	MOVD	200(RSP), R19
	ADD	$224, RSP
	SVC	$44
	// The engine has the program go on here where the system call has
	// ended by then, in a call of the program by the function
	// (callbackFast): the function returns, as it does after its own call.
	MOVD	(g_stack+stack_hi)(g), R20
	SUB	R19, R20, R20
	MOVD	R20, RSP
	SUB	$8, RSP, R29
	RET

TEXT runtime·hostCall<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	SVC	$40
	RET

// hostCallLong is hostCall of a function that may call the program, whose
// stack may be another when it returns (it grew in the call): the stack
// pointer is found again by how far it is from the stack's end, which is
// kept in a register that the engine keeps, as C does.
TEXT runtime·hostCallLong<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	MOVD	(g_stack+stack_hi)(g), R19
	MOVD	RSP, R20
	SUB	R20, R19
	SVC	$40
	MOVD	(g_stack+stack_hi)(g), R20
	SUB	R19, R20
	MOVD	R20, RSP
	RET

// The engine's call of the program: R0 is the function's number (of
// syscall.NewCallback) and R1 its argument, which godotCallback is called
// with (at 32(RSP)). On a thread that is in a call
// of the engine's by the program, g is the g of that call: the stack is
// then the thread's g0's, as it is for C that Go called. On a thread that
// is not, g is zero and the stack is one that the engine has for it.
TEXT runtime·callbackEntry(SB),NOSPLIT|NOFRAME,$0
	CBZ	g, call
	CBZ	R2, entered
	// The goroutine is in a //gd:unsafe function (R3 is the function's
	// return address, the stack pointer is the function's): the call is
	// made on its stack, as one by the function's caller (callbackFast).
	// (R19 is how far under the stack's top that is, as the function has
	// it, which has it kept by the engine.)
	MOVD	(g_stack+stack_hi)(g), R19
	MOVD	RSP, R4
	SUB	R4, R19, R19
	MOVD	R3, R30
	SUB	$8, RSP, R29
	B	runtime·callbackFast(SB)
entered:
	MOVD	g_m(g), R3
	MOVD	m_g0(R3), R3
	MOVD	(g_sched+gobuf_sp)(R3), R4
	MOVD	R4, RSP
call:
	SUB	$48, RSP
	MOVD	R0, 32(RSP)
	MOVD	R1, 40(RSP)
	MOVD	$runtime·godotCallback<ABIInternal>(SB), R0
	MOVD	R0, 8(RSP)
	ADD	$32, RSP, R0
	MOVD	R0, 16(RSP)
	MOVD	$0, 24(RSP)
	BL	runtime·cgocallback(SB)
	MOVD	$0, R0
	SVC	$39
	JMP	0(PC)

// callbackFast is the engine's call of the program on a thread whose
// goroutine is in a //gd:unsafe function (callbackEntry): R0 is the
// function's number, R1 its argument, R2 is 1 where the goroutine is
// counted as running Go, and 2 where it was made one that is in a system
// call, which ends here (godotResume). The goroutine calls the function
// as it calls any (godotCallbackFast): nothing is the scheduler's. It
// returns to the engine with the stack pointer of the //gd:unsafe function
// (R0), which is not what it was if the stack was moved.
TEXT runtime·callbackFast(SB),NOSPLIT,$88-0
	NO_LOCAL_POINTERS
	// (The words under 64(RSP) are where a function that is called with
	// its arguments in registers may keep them.)
	MOVD	R19, 80(RSP)
	MOVD	R0, 64(RSP)
	MOVD	R1, 72(RSP)
	// The goroutine stays on this thread, whose stack the engine's frames
	// of the call are on, from before it can be stopped for another to go
	// on: these two are not, before they have it so.
	CMP	$2, R2
	BNE	running
	BL	runtime·godotResume<ABIInternal>(SB)
	B	run
running:
	// (A goroutine that is on its thread for good has only the count of
	// this to add to: what lockOSThread does besides is done.)
	MOVD	g_lockedm(g), R4
	CBZ	R4, lock
	MOVD	g_m(g), R4
	MOVWU	m_lockedInt(R4), R5
	ADD	$1, R5
	MOVW	R5, m_lockedInt(R4)
	B	run
lock:
	BL	runtime·lockOSThread<ABIInternal>(SB)
run:
	MOVD	64(RSP), R0
	MOVD	72(RSP), R1
	// A number that is not one of the syscall package's table is a func
	// of six words to a word (syscall.NewCallbackWords): it is called
	// with the frame's words, and its result is the frame's first.
	CMP	$4096, R0
	BLO	numbered
	MOVD	R0, R26
	MOVD	R1, R6
	MOVD	0(R6), R0
	MOVD	8(R6), R1
	MOVD	16(R6), R2
	MOVD	24(R6), R3
	MOVD	32(R6), R4
	MOVD	40(R6), R5
	MOVD	(R26), R7
	CALL	(R7)
	MOVD	72(RSP), R6
	MOVD	R0, 0(R6)
	B	called
numbered:
	BL	runtime·godotCallbackFast<ABIInternal>(SB)
called:
	BL	runtime·unlockOSThread<ABIInternal>(SB)
	MOVD	80(RSP), R19
	MOVD	(g_stack+stack_hi)(g), R0
	SUB	R19, R0, R0
	SVC	$39
	JMP	0(PC)

// func exitThread(wait *atomic.Uint32)
TEXT runtime·exitThread(SB),NOSPLIT|NOFRAME,$0-8
	MOVD	wait+0(FP), R0
	// We're done using the stack.
	MOVW	$0, R1
	STLRW	R1, (R0)
	SVC	$25
	JMP	0(PC)

// A thread of newosproc: R0 is its m, the stack is its g0's.
TEXT runtime·threadStart(SB),NOSPLIT|NOFRAME,$0
	MOVD	m_g0(R0), g
	MOVD	R0, g_m(g)
	BL	runtime·mstart(SB)
	SVC	$25
	JMP	0(PC)
