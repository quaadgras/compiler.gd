// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// C's descriptors are the system's. A number that C has is the system's
// descriptor of that number, a copy of the file's (dup), so that native
// code that is given one (a library that dlopen loaded) has the file,
// and one that native code opened (the X server's connection, a Wayland
// display's, ALSA's poll descriptors) is one that C can poll. The
// files' own descriptors, which Go reads and writes, are moved above
// the numbers that C has (from fdBase on, as the runtime's own are:
// internal/runtime/syscall/linux.HighFD), so that C's numbers are what a
// C program's would be: the first that open returns is 3. A file that
// is not the system's (a special of the library's) has a copy of
// /dev/null. A number below fdBase that the system has and C does not is
// native code's (NativeFd).

// fdBase is linux.HighFDBase.
const fdBase = 1000

var placeholder struct {
	once sync.Once
	fd   int
}

// highFD moves fd to the lowest free number from fdBase on, or keeps it
// if it cannot.
func highFD(fd int) int {
	if fd >= fdBase {
		return fd
	}
	r, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_DUPFD_CLOEXEC, fdBase)
	if e != 0 {
		return fd
	}
	syscall.Close(fd)
	return int(r)
}

// sysFd returns the system's descriptor that of's numbers are copies of:
// its file's, moved above fdBase the first time, or /dev/null's. -1 if
// there is none.
func sysFd(of *Ofile) int {
	if of != nil && of.F != nil && of.F != os.Stdin && of.F != os.Stdout && of.F != os.Stderr {
		if of.sys > 0 {
			return int(of.sys)
		}
		if rc, err := of.F.SyscallConn(); err == nil {
			fd := -1
			rc.Control(func(u uintptr) { fd = int(u) })
			if fd >= fdBase {
				of.sys = int32(fd)
				return fd
			}
			if fd >= 0 {
				if hi := highFD(dupOf(fd)); hi >= fdBase {
					// Go's file is the copy above; the one below is
					// closed, a number for C again.
					f := os.NewFile(uintptr(hi), of.F.Name())
					of.F.Close()
					of.F = f
					of.sys = int32(hi)
					return hi
				}
			}
		}
	}
	placeholder.once.Do(func() {
		fd, err := syscall.Open("/dev/null", syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
		if err != nil {
			fd = -1
		}
		placeholder.fd = highFD(fd)
	})
	return placeholder.fd
}

// dupOf returns a copy of fd, or -1.
func dupOf(fd int) int {
	r, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_DUPFD_CLOEXEC, 3)
	if e != 0 {
		return -1
	}
	return int(r)
}

// fdReserve makes the system's lowest free descriptor from min on a copy
// of of's, for a number of C's, and returns it, or -1.
func fdReserve(of *Ofile, min int32) int32 {
	src := sysFd(of)
	if src < 0 {
		return -1
	}
	r, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(src), syscall.F_DUPFD_CLOEXEC, uintptr(max(min, 3)))
	if e != 0 || r >= fdBase {
		if e == 0 {
			syscall.Close(int(r))
		}
		return -1
	}
	return int32(r)
}

// FdReserveAt makes the system's descriptor fd a copy of of's (dup2's),
// in place of what it was: one of native code's is closed, as by dup2.
func FdReserveAt(of *Ofile, fd int32) {
	if fd < 3 || fd >= fdBase {
		return
	}
	if src := sysFd(of); src >= 0 {
		syscall.Dup3(src, int(fd), syscall.O_CLOEXEC)
	}
}

// fdUnreserve closes the system's descriptor fd, C's.
func fdUnreserve(fd int32) {
	if fd >= 3 && fd < fdBase {
		syscall.Close(int(fd))
	}
}

// systemHas reports whether the system has a descriptor fd.
func systemHas(fd int32) bool {
	_, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFD, 0)
	return e == 0
}

// NativeFd reports whether fd is a descriptor of native code's: one
// below fdBase that the system has and C does not. (Go's own are above,
// but for a few that a C program does not name, a process's pidfd.)
func NativeFd(fd int32) bool {
	return fd >= 0 && fd < fdBase && FdFile(fd) == nil && systemHas(fd)
}

// A NativePollFd is the system's struct pollfd.
type NativePollFd struct {
	Fd      int32
	Events  int16
	Revents int16
}

// NativePoll polls fds as the system does, for up to d (forever if
// negative, at once if 0), and returns how many are ready.
func NativePoll(fds []NativePollFd, d time.Duration) (int, syscall.Errno) {
	var ts *syscall.Timespec
	if d >= 0 {
		t := syscall.NsecToTimespec(int64(d))
		ts = &t
	}
	var p unsafe.Pointer
	if len(fds) > 0 {
		p = unsafe.Pointer(&fds[0])
	}
	for {
		n, _, e := syscall.Syscall6(syscall.SYS_PPOLL, uintptr(p), uintptr(len(fds)), uintptr(unsafe.Pointer(ts)), 0, 0, 0)
		if e == syscall.EINTR {
			continue
		}
		return int(n), e
	}
}

// NativeFile returns an os.File of a copy of fd, one of native code's,
// which the caller closes: for what C does with a file that native code
// gave it (mmap of a Wayland keymap's). Or nil.
func NativeFile(fd int32) *os.File {
	d := dupOf(int(fd))
	if d < 0 {
		return nil
	}
	// Named by what it is, which MAP_SHARED's table of mappings is by.
	name := "native"
	var st syscall.Stat_t
	if syscall.Fstat(d, &st) == nil {
		name = "/dev/native/" + itoa(uint64(st.Dev)) + ":" + itoa(st.Ino)
	}
	return os.NewFile(uintptr(highFD(d)), name)
}

func itoa(u uint64) string {
	var b [20]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + u%10)
		if u /= 10; u == 0 {
			return string(b[i:])
		}
	}
}

// NativeClose closes fd, one of native code's (that it gave C to close).
func NativeClose(fd int32) syscall.Errno {
	if err := syscall.Close(int(fd)); err != nil {
		return err.(syscall.Errno)
	}
	return 0
}
