// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package syscall

import "unsafe"

// A program of the engine's has the engine's output (1) and errors (2).
// It has no files as a system has them: an engine's files are read and
// written with the engine's own interface.

// hostWrite is the engine's write (runtime/os_godot.go), pushed via linkname.
//
//go:linkname hostWrite
//go:noescape
func hostWrite(fd uintptr, p unsafe.Pointer, n uintptr) uintptr

const (
	UTIME_OMIT = -0x2
)

func Open(path string, openmode int, perm uint32) (int, error) { return 0, ENOSYS }

func Close(fd int) error { return nil }

func CloseOnExec(fd int) {}

func Mkdir(path string, perm uint32) error { return ENOSYS }

func ReadDirent(fd int, buf []byte) (int, error) { return 0, ENOSYS }

func Stat(path string, st *Stat_t) error { return ENOSYS }

func Lstat(path string, st *Stat_t) error { return ENOSYS }

func Fstat(fd int, st *Stat_t) error {
	if fd < 0 || fd > 2 {
		return EBADF
	}
	*st = Stat_t{Mode: S_IFCHR | 0o600}
	return nil
}

func Unlink(path string) error { return ENOSYS }

func Rmdir(path string) error { return ENOSYS }

func Chmod(path string, mode uint32) error { return ENOSYS }

func Fchmod(fd int, mode uint32) error { return ENOSYS }

func Chown(path string, uid, gid int) error { return ENOSYS }

func Fchown(fd int, uid, gid int) error { return ENOSYS }

func Lchown(path string, uid, gid int) error { return ENOSYS }

func UtimesNano(path string, ts []Timespec) error { return ENOSYS }

func Rename(from, to string) error { return ENOSYS }

func Truncate(path string, length int64) error { return ENOSYS }

func Ftruncate(fd int, length int64) error { return ENOSYS }

func Getcwd(buf []byte) (n int, err error) {
	if len(buf) < 2 {
		return 0, EINVAL
	}
	buf[0], buf[1] = '/', 0
	return 2, nil
}

func Chdir(path string) (err error) { return ENOSYS }

func Fchdir(fd int) error { return ENOSYS }

func Readlink(path string, buf []byte) (n int, err error) { return 0, ENOSYS }

func Link(path, link string) error { return ENOSYS }

func Symlink(path, link string) error { return ENOSYS }

func Fsync(fd int) error { return nil }

func Read(fd int, b []byte) (int, error) {
	if fd == 0 {
		return 0, nil // the end: there is no input
	}
	return 0, EBADF
}

func Write(fd int, b []byte) (int, error) {
	if fd != 1 && fd != 2 {
		return 0, EBADF
	}
	if len(b) == 0 {
		return 0, nil
	}
	return int(hostWrite(uintptr(fd), unsafe.Pointer(&b[0]), uintptr(len(b)))), nil
}

func Pread(fd int, b []byte, offset int64) (int, error) { return 0, ESPIPE }

func Pwrite(fd int, b []byte, offset int64) (int, error) { return 0, ESPIPE }

func Seek(fd int, offset int64, whence int) (int64, error) { return 0, ESPIPE }

func Dup(fd int) (int, error) { return 0, ENOSYS }

func Dup2(fd, newfd int) error { return ENOSYS }

func Pipe(fd []int) error { return ENOSYS }
