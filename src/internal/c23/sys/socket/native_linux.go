// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package socket

import (
	c23 "internal/c23"
	"syscall"
	"unsafe"
)

// The system's own sockets. An AF_UNIX stream socket is one, since what
// is at its other end may be another process, or native code, that
// descriptors are passed to and from (SCM_RIGHTS). It is a descriptor of
// the system's (c23.NativeFd), and each function is the system call, of
// memory that was checked.

const nativeUnix = c23.CanMapFile

func native(fd int32) bool { return nativeUnix && c23.NativeFd(fd) }

func nativeSocket(typ, flags, proto int32) int32 {
	return c23.NativeSocket(AF_UNIX, typ|flags, proto)
}

// in is the n bytes at p, which the system reads, or nil.
func in(p *c23.Void, n uint64) unsafe.Pointer {
	if n == 0 || Addr(p) == 0 {
		return nil
	}
	return unsafe.Pointer(&c23.BytesAt(p, uintptr(n))[0])
}

// out is the n bytes at p, which the system writes, or nil.
func out(p *c23.Void, n uint64) unsafe.Pointer {
	if n == 0 || Addr(p) == 0 {
		return nil
	}
	return unsafe.Pointer(&c23.Writable(p, uintptr(n))[0])
}

func nativeBind(fd int32, addr *c23.Void, n uint32) int32 {
	return int32(c23.NativeCall(syscall.SYS_BIND, uintptr(fd), in(addr, uint64(n)), uintptr(n), 0, nil, nil))
}

func nativeConnect(fd int32, addr *c23.Void, n uint32) int32 {
	return int32(c23.NativeCall(syscall.SYS_CONNECT, uintptr(fd), in(addr, uint64(n)), uintptr(n), 0, nil, nil))
}

func nativeListen(fd, backlog int32) int32 {
	if err := syscall.Listen(int(fd), int(backlog)); err != nil {
		return int32(fail(err))
	}
	return 0
}

func nativeShutdown(fd, how int32) int32 {
	if err := syscall.Shutdown(int(fd), int(how)); err != nil {
		return int32(fail(err))
	}
	return 0
}

// nativeName is a system call that gives a socket's name: accept4,
// getsockname or getpeername.
func nativeName(trap uintptr, fd int32, addr, alen *c23.Void, flags uintptr) int32 {
	var p, l unsafe.Pointer
	if Addr(addr) != 0 && Addr(alen) != 0 {
		p = out(addr, uint64(c23.Load32(alen)))
		l = out(alen, 4)
	}
	for {
		r, _, e := syscall.Syscall6(trap, uintptr(fd), uintptr(p), uintptr(l), flags, 0, 0)
		if e == syscall.EINTR {
			continue
		}
		if e != 0 {
			return errno(int32(e))
		}
		return int32(r)
	}
}

func nativeAccept(fd int32, addr, n *c23.Void, flags int32) int32 {
	return nativeName(syscall.SYS_ACCEPT4, fd, addr, n, uintptr(flags|syscall.SOCK_CLOEXEC))
}

func nativeSockname(fd int32, addr, n *c23.Void) int32 {
	return nativeName(syscall.SYS_GETSOCKNAME, fd, addr, n, 0)
}

func nativePeername(fd int32, addr, n *c23.Void) int32 {
	return nativeName(syscall.SYS_GETPEERNAME, fd, addr, n, 0)
}

func nativeSendto(fd int32, buf *c23.Void, n uint64, flags int32, addr *c23.Void, alen uint32) int64 {
	for {
		r, _, e := syscall.Syscall6(syscall.SYS_SENDTO, uintptr(fd), uintptr(in(buf, n)), uintptr(n), uintptr(flags|MSG_NOSIGNAL), uintptr(in(addr, uint64(alen))), uintptr(alen))
		if e == syscall.EINTR {
			continue
		}
		if e != 0 {
			return int64(errno(int32(e)))
		}
		return int64(r)
	}
}

func nativeRecvfrom(fd int32, buf *c23.Void, n uint64, flags int32, addr, alen *c23.Void) int64 {
	var p, l unsafe.Pointer
	if Addr(addr) != 0 && Addr(alen) != 0 {
		p = out(addr, uint64(c23.Load32(alen)))
		l = out(alen, 4)
	}
	for {
		r, _, e := syscall.Syscall6(syscall.SYS_RECVFROM, uintptr(fd), uintptr(out(buf, n)), uintptr(n), uintptr(flags), uintptr(p), uintptr(l))
		if e == syscall.EINTR {
			continue
		}
		if e != 0 {
			return int64(errno(int32(e)))
		}
		return int64(r)
	}
}

func nativeGetsockopt(fd, level, name int32, val, vlen *c23.Void) int32 {
	p, l := out(val, uint64(c23.Load32(vlen))), out(vlen, 4)
	_, _, e := syscall.Syscall6(syscall.SYS_GETSOCKOPT, uintptr(fd), uintptr(level), uintptr(name), uintptr(p), uintptr(l), 0)
	if e != 0 {
		return errno(int32(e))
	}
	return 0
}

func nativeSetsockopt(fd, level, name int32, val *c23.Void, vlen uint32) int32 {
	_, _, e := syscall.Syscall6(syscall.SYS_SETSOCKOPT, uintptr(fd), uintptr(level), uintptr(name), uintptr(in(val, uint64(vlen))), uintptr(vlen), 0)
	if e != 0 {
		return errno(int32(e))
	}
	return 0
}

// nativeMsg is the system's struct msghdr of msg, with the control
// message ctl.
func nativeMsg(msg *c23.Void, write bool, ctl []byte) *syscall.Msghdr {
	h := new(syscall.Msghdr)
	if name, n := c23.LoadPtr(msg), c23.Load32(c23.Add(msg, mNameLen)); Addr(name) != 0 && n != 0 {
		if write {
			h.Name = (*byte)(out(name, uint64(n)))
		} else {
			h.Name = (*byte)(in(name, uint64(n)))
		}
		h.Namelen = n
	}
	vs := iovecs(msg, write)
	iov := make([]syscall.Iovec, len(vs))
	for i, v := range vs {
		iov[i].Base = &v[0]
		iov[i].SetLen(len(v))
	}
	if len(iov) > 0 {
		h.Iov = &iov[0]
		h.Iovlen = uint64(len(iov))
	}
	if len(ctl) > 0 {
		h.Control = &ctl[0]
		h.SetControllen(len(ctl))
	}
	return h
}

func nativeSendmsg(fd int32, msg *c23.Void, flags int32) int64 {
	var ctl []byte
	if p, n := c23.LoadPtr(c23.Add(msg, mCtl)), c23.LoadLong(c23.Add(msg, mCtlLen)); Addr(p) != 0 && n > 0 {
		ctl = append(ctl, c23.BytesAt(p, uintptr(n))...)
	}
	h := nativeMsg(msg, false, ctl)
	for {
		r, _, e := syscall.Syscall(syscall.SYS_SENDMSG, uintptr(fd), uintptr(unsafe.Pointer(h)), uintptr(flags|MSG_NOSIGNAL))
		if e == syscall.EINTR {
			continue
		}
		if e != 0 {
			return int64(errno(int32(e)))
		}
		return int64(r)
	}
}

func nativeRecvmsg(fd int32, msg *c23.Void, flags int32) int64 {
	p, n := c23.LoadPtr(c23.Add(msg, mCtl)), c23.LoadLong(c23.Add(msg, mCtlLen))
	var ctl []byte
	if Addr(p) != 0 && n > 0 {
		ctl = make([]byte, n)
	}
	h := nativeMsg(msg, true, ctl)
	var r uintptr
	for {
		var e syscall.Errno
		r, _, e = syscall.Syscall(syscall.SYS_RECVMSG, uintptr(fd), uintptr(unsafe.Pointer(h)), uintptr(flags|MSG_CMSG_CLOEXEC))
		if e == syscall.EINTR {
			continue
		}
		if e != 0 {
			return int64(errno(int32(e)))
		}
		break
	}
	ctl = ctl[:min(len(ctl), int(h.Controllen))]
	if len(ctl) > 0 {
		copy(c23.Writable(p, uintptr(len(ctl))), ctl)
		if msgs, err := syscall.ParseSocketControlMessage(ctl); err == nil {
			for i := range msgs {
				if fds, err := syscall.ParseUnixRights(&msgs[i]); err == nil {
					for _, fd := range fds {
						c23.AdoptFd(int32(fd))
					}
				}
			}
		}
	}
	c23.Store32(c23.Add(msg, mNameLen), h.Namelen)
	c23.StoreLong(c23.Add(msg, mCtlLen), int64(len(ctl)))
	c23.Store32(c23.Add(msg, mFlags), uint32(h.Flags))
	return int64(r)
}
