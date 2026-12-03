// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Devices, and what else has descriptors that only the system knows: they
// are the system's descriptors and nothing of Go's, as native code's are
// (NativeFd), and what C does with one is the system call. A read gives
// what the system gives (a report of a HID device's, whole events), which
// what is read ahead would not be.

// deviceDirs are where the devices that C opens so are.
var deviceDirs = [...]string{"/dev/input/", "/dev/hidraw", "/dev/video", "/dev/uinput"}

// openDevice opens name as the system does if it is one of those devices:
// ok is false if it is not.
func openDevice(name string, flags int32) (fd int32, ok bool) {
	dev := false
	if strings.Contains(name, "/../") || strings.HasSuffix(name, "/..") {
		// A name that leaves the directory is of some other device
		// (/dev/input/../ptmx), whose requests are not these.
		return 0, false
	}
	for _, d := range deviceDirs {
		dev = dev || strings.HasPrefix(name, d)
	}
	if !dev {
		return 0, false
	}
	var st syscall.Stat_t
	if err := syscall.Stat(name, &st); err != nil || st.Mode&syscall.S_IFMT != syscall.S_IFCHR {
		return 0, false
	}
	n, err := syscall.Open(name, int(flags)&(O_ACCMODE|O_NONBLOCK)|syscall.O_CLOEXEC, 0)
	if err != nil {
		SetErrnoOf(err)
		return -1, true
	}
	return nativeNew(n), true
}

// nativeNew is fd, a new descriptor of the system's, as a number of C's:
// it is below fdBase, which Go's own are not.
func nativeNew(fd int) int32 {
	if fd >= fdBase {
		syscall.Close(fd)
		SetErrno(EMFILE)
		return -1
	}
	return int32(fd)
}

// NativeRead is read of a descriptor of native code's or a device's.
func NativeRead(fd int32, b []byte) (int, error) {
	for {
		n, err := syscall.Read(int(fd), b)
		if err == syscall.EINTR {
			continue
		}
		return max(n, 0), err
	}
}

// NativeWrite is write of one.
func NativeWrite(fd int32, b []byte) (int, error) {
	for {
		n, err := syscall.Write(int(fd), b)
		if err == syscall.EINTR {
			continue
		}
		return max(n, 0), err
	}
}

// NativeFcntl is fcntl of one, for a command that takes an integer.
func NativeFcntl(fd, cmd, arg int32) int32 {
	r, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(cmd), uintptr(arg))
	if e != 0 {
		SetErrno(int32(e))
		return -1
	}
	return int32(r)
}

// DeviceFd reports whether fd is a descriptor of native code's or a
// device's that is a character device.
func DeviceFd(fd int32) bool {
	if !NativeFd(fd) {
		return false
	}
	var st syscall.Stat_t
	return syscall.Fstat(int(fd), &st) == nil && st.Mode&syscall.S_IFMT == syscall.S_IFCHR
}

// DeviceIoctl is the system's ioctl of a device: req says how much memory
// arg points to (arg's own value is what is passed if it says none), which
// the caller has checked that no pointer is in. Its bytes are all that the
// system reads or writes.
func DeviceIoctl(fd int32, req uint64, arg *Void, size uintptr, write bool) int32 {
	var p unsafe.Pointer
	if size != 0 {
		if write {
			p = unsafe.Pointer(&Writable(arg, size)[0])
		} else {
			p = Check(arg, size)
		}
	} else {
		p = unsafe.Pointer(arg)
	}
	r, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(uint32(req)), uintptr(p))
	if e != 0 {
		SetErrno(int32(e))
		return -1
	}
	return int32(r)
}

// DeviceIoctlInt is DeviceIoctl for an integer.
func DeviceIoctlInt(fd int32, req uint64, arg int64) int32 {
	r, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(uint32(req)), uintptr(arg))
	if e != 0 {
		SetErrno(int32(e))
		return -1
	}
	return int32(r)
}

// AdoptFd makes fd, a descriptor of the system's that C was given, the
// descriptor of a file of C's if it is a regular file's (shared memory's,
// which C maps and truncates). Another is C's to read, write and poll as
// it is (NativeFd).
func AdoptFd(fd int32) {
	var st syscall.Stat_t
	if fd < 3 || fd >= fdBase || syscall.Fstat(int(fd), &st) != nil || st.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return
	}
	f := NativeFile(fd)
	if f == nil {
		return
	}
	fl, _, _ := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFL, 0)
	FdMu.Lock()
	defer FdMu.Unlock()
	for int(fd) >= len(FdTab) {
		FdTab = append(FdTab, nil)
	}
	if FdTab[fd] == nil {
		FdTab[fd] = &FdEntry{Of: &Ofile{F: f, Refs: 1, Flags: int32(fl)}, Cloexec: true}
	}
}

// NativeSocket is socket, the system's.
func NativeSocket(family, typ, proto int32) int32 {
	fd, err := syscall.Socket(int(family), int(typ)|syscall.SOCK_CLOEXEC, int(proto))
	if err != nil {
		SetErrnoOf(err)
		return -1
	}
	return nativeNew(fd)
}

// NativeCall is a system call on a descriptor of the system's: its
// result, or -1 and errno. What its pointers point to was checked.
func NativeCall(trap, a1 uintptr, p2 unsafe.Pointer, a3, a4 uintptr, p5, p6 unsafe.Pointer) int64 {
	for {
		r, _, e := syscall.Syscall6(trap, a1, uintptr(p2), a3, a4, uintptr(p5), uintptr(p6))
		if e == syscall.EINTR {
			continue
		}
		if e != 0 {
			SetErrno(int32(e))
			return -1
		}
		return int64(r)
	}
}

// Inotify functions.

func InotifyInit(flags int32) int32 {
	fd, err := syscall.InotifyInit1(int(flags))
	if err != nil {
		SetErrnoOf(err)
		return -1
	}
	return nativeNew(fd)
}

func InotifyAddWatch(fd int32, path string, mask uint32) int32 {
	wd, err := syscall.InotifyAddWatch(int(fd), path, mask)
	if err != nil {
		SetErrnoOf(err)
		return -1
	}
	return int32(wd)
}

func InotifyRmWatch(fd, wd int32) int32 {
	if _, err := syscall.InotifyRmWatch(int(fd), uint32(wd)); err != nil {
		SetErrnoOf(err)
		return -1
	}
	return 0
}

// MapFile maps length bytes of fd, the system's, shared with whoever else
// maps it: memory of the system's, whose bounds are the mapping's.
//
//go:nocheckptr
func MapFile(fd int, length uint64, off int64, write bool) (*Void, error) {
	prot := uintptr(syscall.PROT_READ)
	if write {
		prot |= syscall.PROT_WRITE
	}
	r, _, e := syscall.Syscall6(syscall.SYS_MMAP, 0, uintptr(length), prot, syscall.MAP_SHARED, uintptr(fd), uintptr(off))
	if e != 0 {
		return nil, e
	}
	return (*Void)(unsafe.Pointer(r)), nil
}

// UnmapFile unmaps what MapFile mapped. The addresses stay taken: a
// pointer that C still has faults, and is to nothing else.
func UnmapFile(p *Void, length uint64) {
	syscall.Syscall6(syscall.SYS_MMAP, Addr(p), uintptr(length), syscall.PROT_NONE, syscall.MAP_PRIVATE|syscall.MAP_ANON|syscall.MAP_FIXED|syscall.MAP_NORESERVE, ^uintptr(0), 0)
}

// CanMapFile reports whether memory of the system's is C's to use.
const CanMapFile = runtimeAMD64

// memFile reports whether f is the memory of a process (/proc/pid/mem,
// by whatever name the program opened it): reads and writes of it are
// of memory that the program was not given.
func memFile(f *os.File) bool {
	c, err := f.SyscallConn()
	if err != nil {
		return false
	}
	mem := false
	c.Control(func(fd uintptr) {
		const procfs = 0x9fa0
		var st syscall.Statfs_t
		if syscall.Fstatfs(int(fd), &st) != nil || st.Type != procfs {
			return
		}
		link, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(fd)))
		mem = err != nil || strings.HasSuffix(link, "/mem")
	})
	return mem
}
