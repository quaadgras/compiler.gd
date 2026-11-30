// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#include "textflag.h"
#include "cgo/abi_arm64.h"

TEXT _rt0_arm64_darwin(SB),NOSPLIT,$0
	// Darwin puts argc and argv in R0 and R1,
	// so there is no need to go through _rt0_arm64.
	JMP	runtime·rt0_go(SB)

// When linking with -buildmode=c-archive or -buildmode=c-shared,
// this symbol is called from a global initialization function.
TEXT _rt0_arm64_darwin_lib(SB),NOSPLIT,$0
	JMP	_rt0_arm64_lib(SB)

// The entry point of a program the linker's -zdata compresses the data of.
TEXT _rt0_arm64_darwin_zdata(SB),NOSPLIT|NOFRAME,$0
	SUB	$64, RSP
	STP	(R0, R1), 32(RSP)	// argc and argv
	MOVD	LR, 48(RSP)
	MOVD	$0, g			// there is no g yet
	MOVD	$runtime·end(SB), R0
	MOVD	$runtime·text(SB), R1
	// 8(RSP) and above are room for the callee to spill R0 and R1.
	BL	runtime·zdataStart<ABIInternal>(SB)
	MOVD	$0, R0
	BL	runtime·zdataWork<ABIInternal>(SB)
	BL	runtime·zdataFinish<ABIInternal>(SB)
	LDP	32(RSP), (R0, R1)
	MOVD	48(RSP), LR
	ADD	$64, RSP
	JMP	runtime·rt0_go(SB)

TEXT runtime·zdataThread(SB),NOSPLIT,$192
	SAVE_R19_TO_R28(24)
	SAVE_F8_TO_F15(104)
	MOVD	$0, g
	// R0 is i. Not a direct call: it is not on the stack of the caller of
	// zdataSpawn, to the linker's check of the stack of nosplit functions.
	MOVD	$runtime·zdataWork<ABIInternal>(SB), R1
	BL	(R1)
	RESTORE_R19_TO_R28(24)
	RESTORE_F8_TO_F15(104)
	MOVD	$0, R0
	RET

// func zdataCall(fn, a1, a2, a3, a4, a5, a6 uintptr) uintptr
TEXT runtime·zdataCall<ABIInternal>(SB),NOSPLIT,$0
	MOVD	R0, R9
	MOVD	R1, R0
	MOVD	R2, R1
	MOVD	R3, R2
	MOVD	R4, R3
	MOVD	R5, R4
	MOVD	R6, R5
	BL	(R9)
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
