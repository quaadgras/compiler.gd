// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot && !thasm && msvc

package runtime

// hosttls sets tls_g, where a thread's word is (rt0_go calls it).
func hosttls()

// osSetupTLS is called by needm to set up TLS for non-Go threads: the
// thread's word points at mp.tls.
//
// Defined in assembly.
func osSetupTLS(mp *m)
