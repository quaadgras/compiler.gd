// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package x509

import "syscall"

// Possible certificate files; stop after finding one.
var certFiles = []string{}

// Possible directories with certificate files; all will be read.
var certDirectories = []string{}

// The certificates are the ones that the engine has of the system.
func init() {
	engineRoots = func() []byte { return []byte(syscall.SystemCertificates()) }
}
