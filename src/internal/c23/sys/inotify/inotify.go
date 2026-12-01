// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package inotify is sys/inotify.h: the system's.
package inotify

import c23 "internal/c23"

func InotifyInit() int32 { return c23.InotifyInit(0) }

func InotifyInit1(flags int32) int32 { return c23.InotifyInit(flags) }

func InotifyAddWatch(fd int32, path *c23.Void, mask uint32) int32 {
	return c23.InotifyAddWatch(fd, c23.GoString(path), mask)
}

func InotifyRmWatch(fd, wd int32) int32 { return c23.InotifyRmWatch(fd, wd) }
