// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot && !thasm

#include "textflag.h"

// The engine starts the program by calling go_main, as C calls a function
// of no arguments, on a stack of at least a megabyte. It does not return.
// There are no arguments and there is no environment.
TEXT go_main(SB),NOSPLIT|NOFRAME,$0
	SUB	$32, RSP
	BL	runtime·hosttp(SB)
	MOVD	$0, 0(RSP)	// (the end of the arguments)
	MOVD	$0, 8(RSP)	// (the end of the environment)
	MOVD	$0, 16(RSP)
	MOVD	$0, R0		// argc
	MOVD	RSP, R1		// argv
	MOVD	$runtime·rt0_go(SB), R2
	BL	(R2)
