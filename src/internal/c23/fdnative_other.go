// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !linux

package c23

import (
	"os"
	"syscall"
	"time"
)

// Where native code is not called, the descriptors are the program's only.

func fdReserve(of *Ofile, min int32) int32 { return -1 }
func FdReserveAt(of *Ofile, fd int32)      {}
func fdUnreserve(fd int32)                 {}
func NativeFd(fd int32) bool               { return false }

type NativePollFd struct {
	Fd      int32
	Events  int16
	Revents int16
}

func NativePoll(fds []NativePollFd, d time.Duration) (int, syscall.Errno) { return 0, syscall.ENOSYS }

func NativeFile(fd int32) *os.File       { return nil }
func NativeClose(fd int32) syscall.Errno { return syscall.EBADF }
