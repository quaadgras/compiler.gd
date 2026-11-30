// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#include "textflag.h"

TEXT _rt0_arm64_linux(SB),NOSPLIT,$0
	JMP	_rt0_arm64(SB)

// When building with -buildmode=c-shared, this symbol is called when the shared
// library is loaded.
TEXT _rt0_arm64_linux_lib(SB),NOSPLIT,$0
	JMP	_rt0_arm64_lib(SB)

// The entry point of a program the linker's -zdata compresses the data of.
TEXT _rt0_arm64_linux_zdata(SB),NOSPLIT|NOFRAME,$0
	MOVD	$0, g		// there is no g yet
	MOVD	$runtime·end(SB), R0
	MOVD	$runtime·text(SB), R1
	SUB	$32, RSP	// room for the callee to spill R0 and R1
	BL	runtime·zdataStart<ABIInternal>(SB)
	MOVD	$0, R0
	BL	runtime·zdataWork<ABIInternal>(SB)
	BL	runtime·zdataFinish<ABIInternal>(SB)
	ADD	$32, RSP
	JMP	_rt0_arm64(SB)

// func zdataClone(top, tid, i uintptr) int
TEXT runtime·zdataClone<ABIInternal>(SB),NOSPLIT|NOFRAME,$0
	MOVD	R2, R9		// i
	MOVD	R1, R2		// parent_tid
	MOVD	R1, R4		// child_tid
	MOVD	R0, R1		// stack
	// CLONE_VM|FS|FILES|SIGHAND|THREAD|SYSVSEM|PARENT_SETTID|CHILD_CLEARTID
	MOVD	$0x350f00, R0
	MOVD	$0, R3
	MOVD	$220, R8	// clone
	SVC
	CBZ	R0, child
	RET
child:
	MOVD	$0, g
	MOVD	R9, R0
	// Not a direct call: it is not on the stack of the caller,
	// to the linker's check of the stack of nosplit functions.
	MOVD	$runtime·zdataWork<ABIInternal>(SB), R1
	BL	(R1)
	MOVD	$0, R0
	MOVD	$93, R8		// exit
	SVC
	BRK
