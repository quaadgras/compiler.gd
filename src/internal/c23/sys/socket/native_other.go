// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !linux

package socket

import c23 "internal/c23"

const nativeUnix = false

func native(fd int32) bool { return false }

func nativeSocket(typ, flags, proto int32) int32                        { return -1 }
func nativeBind(fd int32, addr *c23.Void, n uint32) int32               { return -1 }
func nativeConnect(fd int32, addr *c23.Void, n uint32) int32            { return -1 }
func nativeListen(fd, backlog int32) int32                              { return -1 }
func nativeShutdown(fd, how int32) int32                                { return -1 }
func nativeAccept(fd int32, addr, n *c23.Void, flags int32) int32       { return -1 }
func nativeSockname(fd int32, addr, n *c23.Void) int32                  { return -1 }
func nativePeername(fd int32, addr, n *c23.Void) int32                  { return -1 }
func nativeGetsockopt(fd, level, name int32, val, vlen *c23.Void) int32 { return -1 }
func nativeSendmsg(fd int32, msg *c23.Void, flags int32) int64          { return -1 }
func nativeRecvmsg(fd int32, msg *c23.Void, flags int32) int64          { return -1 }

func nativeSendto(fd int32, buf *c23.Void, n uint64, flags int32, addr *c23.Void, alen uint32) int64 {
	return -1
}

func nativeRecvfrom(fd int32, buf *c23.Void, n uint64, flags int32, addr, alen *c23.Void) int64 {
	return -1
}

func nativeSetsockopt(fd, level, name int32, val *c23.Void, vlen uint32) int32 { return -1 }
