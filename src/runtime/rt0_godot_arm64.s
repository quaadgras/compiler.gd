// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build thasm

#include "textflag.h"

// The engine starts a program here, on a stack of its own. There are no
// arguments and there is no environment.
TEXT _rt0_arm64_godot(SB),NOSPLIT|NOFRAME,$0
	SUB	$16, RSP
	MOVD	$0, 0(RSP)	// (the end of the arguments)
	MOVD	$0, 8(RSP)	// (the end of the environment)
	MOVD	$0, R0		// argc
	MOVD	RSP, R1		// argv
	MOVD	$runtime·rt0_go(SB), R2
	BL	(R2)
