// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build msvc

package runtime

// godotMSVC is whether the program is an object for the linker of an
// engine that is built with Microsoft's compiler (GOOS=godot,
// -buildmode=msvc), whose convention for calling C's functions is that
// one's (sys_godot_msvc_amd64.s) and whose threads the system keeps the
// stacks of.
const godotMSVC = true
