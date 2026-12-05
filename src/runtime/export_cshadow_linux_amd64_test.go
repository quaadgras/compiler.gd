// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import "unsafe"

// CShadowStackVar is cShadowStackVar of the address p.
func CShadowStackVar(p unsafe.Pointer) (base, size uintptr, ok bool) {
	return cShadowStackVar(uintptr(p))
}
