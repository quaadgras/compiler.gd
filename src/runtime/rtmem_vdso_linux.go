// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && (386 || amd64 || arm || arm64 || loong64 || mips64 || mips64le || ppc64 || ppc64le || riscv64 || s390x)

package runtime

// rtVdsoOwned reports whether a is an address of the vdso, or of its
// data, which the system maps below it: the process's own, as its first
// stack is (rtProcOwned).
func rtVdsoOwned(a uintptr) bool {
	const data = 256 << 10
	return vdsoLoadStart != 0 && vdsoLoadStart-data <= a && a < vdsoLoadEnd+physPageSize
}
