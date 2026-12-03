// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !linux

package c23

import (
	"os"
	"syscall"
)

func openDevice(name string, flags int32) (fd int32, ok bool) { return 0, false }
func NativeRead(fd int32, b []byte) (int, error)              { return 0, syscall.EBADF }
func NativeWrite(fd int32, b []byte) (int, error)             { return 0, syscall.EBADF }
func DeviceFd(fd int32) bool                                  { return false }

func NativeFcntl(fd, cmd, arg int32) int32 {
	SetErrno(EBADF)
	return -1
}

func DeviceIoctl(fd int32, req uint64, arg *Void, size uintptr, write bool) int32 {
	SetErrno(ENOTTY)
	return -1
}

func DeviceIoctlInt(fd int32, req uint64, arg int64) int32 {
	SetErrno(ENOTTY)
	return -1
}

func InotifyInit(flags int32) int32 {
	SetErrno(ENOSYS)
	return -1
}

func InotifyAddWatch(fd int32, path string, mask uint32) int32 {
	SetErrno(ENOSYS)
	return -1
}

func InotifyRmWatch(fd, wd int32) int32 {
	SetErrno(ENOSYS)
	return -1
}

func MapFile(fd int, length uint64, off int64, write bool) (*Void, error) {
	return nil, syscall.ENOSYS
}

func UnmapFile(p *Void, length uint64) {}

const CanMapFile = false && runtimeAMD64

func memFile(f *os.File) bool { return false }
