// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

#include "textflag.h"

// The engine starts the program by calling go_main, as C calls a function
// of no arguments, on a stack of at least a megabyte. It does not return.
// There are no arguments and there is no environment.
TEXT go_main(SB),NOSPLIT|NOFRAME,$0
	SUBQ	$24, SP		// (16 more would have the stack as a call has it: rt0_go aligns it)
	MOVQ	$0, 0(SP)	// (the end of the arguments)
	MOVQ	$0, 8(SP)	// (the end of the environment)
	MOVQ	$0, 16(SP)
	MOVQ	$0, DI		// argc
	MOVQ	SP, SI		// argv
	JMP	runtime·rt0_go(SB)
