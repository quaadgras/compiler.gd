// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build thasm

package runtime

// godotTraces is called as an execution trace starts and after it ends.
func godotTraces(on bool) {
	if on {
		hostEager(1)
	} else {
		hostEager(0)
	}
}
