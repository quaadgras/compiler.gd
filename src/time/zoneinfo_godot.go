// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package time

// There are no files of zones: a program has the zones it imports
// (time/tzdata), and its local time is UTC.
var platformZoneSources = []string{}

func initLocal() {
	localLoc.name = "UTC"
}
