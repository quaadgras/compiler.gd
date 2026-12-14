// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !msvc

package runtime

// godotMSVC is whether the program is an object for the linker of an
// engine that is built with Microsoft's compiler (GOOS=godot,
// -buildmode=msvc).
const godotMSVC = false
