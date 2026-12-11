// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !cmd_go_bootstrap

package thasm

import _ "embed"

// standardKinds is kinds.txt, the kinds of instruction of the standard set.
//
//go:embed kinds.txt
var standardKinds string
