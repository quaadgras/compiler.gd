// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package net

import (
	"context"
	"internal/poll"
	"io"
	"os"
	"sync/atomic"
	"syscall"
	"time"
)

// The network of a program of the engine's is the engine's: a netFD is
// one of its connections, servers or packet peers (package syscall's
// TCPPeer, TCPServer and UDPPeer), whose methods do not wait. What has
// nothing yet is asked again, a little later each time (to waitMax), until
// it has, its deadline has passed or it was closed: the engine has no way
// to wait for several, or to be told.
//
// There is TCP and UDP, to addresses of IPv4 and IPv6. A connection's own
// address is its port (the engine does not say which of the machine's
// addresses it is made from), half of one cannot be closed, and there are
// no options but TCP's delay, which is off.

const (
	waitMin = 20 * time.Microsecond
	waitMax = time.Millisecond
)

// Network file descriptor.
type netFD struct {
	// (Of no file: for the methods of a connection that are of a
	// system's descriptor, which fail.)
	pfd poll.FD

	tcp    *syscall.TCPPeer
	server *syscall.TCPServer
	udp    *syscall.UDPPeer

	closed    atomic.Bool
	rdeadline atomic.Int64 // in nanoseconds since 1970, zero for none
	wdeadline atomic.Int64

	// immutable until Close
	family      int
	sotype      int
	isConnected bool // handshake completed or use of association with peer
	net         string
	laddr       Addr
	raddr       Addr
}

func sysSocket(family, sotype, proto int) (int, error) {
	return 0, os.NewSyscallError("socket", syscall.ENOSYS)
}

// wait calls try until its error is not EAGAIN, the deadline has passed,
// the descriptor is closed or ctx is done.
func (fd *netFD) wait(ctx context.Context, deadline *atomic.Int64, try func() error) error {
	pause := waitMin
	for {
		if fd.closed.Load() {
			return poll.ErrNetClosing
		}
		if err := try(); err != syscall.EAGAIN {
			return err
		}
		if deadline != nil {
			if d := deadline.Load(); d != 0 && time.Now().UnixNano() >= d {
				return poll.ErrDeadlineExceeded
			}
		}
		if ctx != nil {
			select {
			case <-ctx.Done():
				return mapErr(ctx.Err())
			default:
			}
		}
		time.Sleep(pause)
		if pause *= 2; pause > waitMax {
			pause = waitMax
		}
	}
}

// engineHost is an address as the engine takes one to listen at or to be
// bound to: "*" is all of the machine's.
func engineHost(ip IP, family int) string {
	if len(ip) == 0 || ip.IsUnspecified() {
		if family == syscall.AF_INET || ip.To4() != nil {
			return "0.0.0.0"
		}
		return "*"
	}
	return ip.String()
}

func unspecified(family int) IP {
	if family == syscall.AF_INET {
		return IPv4zero
	}
	return IPv6unspecified
}

func socket(ctx context.Context, net string, family, sotype, proto int, ipv6only bool, laddr, raddr sockaddr, ctrlCtxFn func(context.Context, string, string, syscall.RawConn) error) (*netFD, error) {
	if ctrlCtxFn != nil {
		return nil, os.NewSyscallError("socket", syscall.ENOTSUP)
	}
	fd := &netFD{family: family, sotype: sotype, net: net}
	var err error
	switch sotype {
	case syscall.SOCK_STREAM:
		// (An address that there is none of is a nil pointer of its type.)
		local, lok := laddr.(*TCPAddr)
		remote, rok := raddr.(*TCPAddr)
		if laddr != nil && !lok || raddr != nil && !rok {
			return nil, os.NewSyscallError("socket", syscall.EAFNOSUPPORT)
		}
		if remote == nil {
			err = fd.listenTCP(local)
		} else {
			err = fd.dialTCP(ctx, local, remote)
		}
	case syscall.SOCK_DGRAM:
		local, lok := laddr.(*UDPAddr)
		remote, rok := raddr.(*UDPAddr)
		if laddr != nil && !lok || raddr != nil && !rok {
			return nil, os.NewSyscallError("socket", syscall.EAFNOSUPPORT)
		}
		err = fd.openUDP(local, remote)
	default:
		return nil, os.NewSyscallError("socket", syscall.ENOTSUP)
	}
	if err != nil {
		fd.Close()
		return nil, err
	}
	return fd, nil
}

func (fd *netFD) listenTCP(local *TCPAddr) error {
	if local == nil {
		local = &TCPAddr{}
	}
	server, err := syscall.ListenTCP(engineHost(local.IP, fd.family), local.Port)
	if err != nil {
		return os.NewSyscallError("listen", err)
	}
	fd.server = server
	ip := local.IP
	if len(ip) == 0 {
		ip = unspecified(fd.family)
	}
	fd.laddr = &TCPAddr{IP: ip, Port: server.Port(), Zone: local.Zone}
	return nil
}

func (fd *netFD) dialTCP(ctx context.Context, local, remote *TCPAddr) error {
	tcp, err := syscall.NewTCPPeer()
	if err != nil {
		return os.NewSyscallError("socket", err)
	}
	fd.tcp = tcp
	if local != nil && (local.Port != 0 || len(local.IP) != 0 && !local.IP.IsUnspecified()) {
		if err := tcp.Bind(engineHost(local.IP, fd.family), local.Port); err != nil {
			return os.NewSyscallError("bind", err)
		}
	}
	ip := remote.IP
	if len(ip) == 0 || ip.IsUnspecified() {
		ip = loopbackIP(fd.net)
	}
	if err := tcp.Connect(ip.String(), remote.Port); err != nil {
		return os.NewSyscallError("connect", err)
	}
	var deadline atomic.Int64
	if d, ok := ctx.Deadline(); ok {
		deadline.Store(d.UnixNano())
	}
	err = fd.wait(ctx, &deadline, func() error {
		switch tcp.Status() {
		case syscall.PeerConnected:
			return nil
		case syscall.PeerConnecting:
			return syscall.EAGAIN
		default:
			return os.NewSyscallError("connect", syscall.ECONNREFUSED)
		}
	})
	if err != nil {
		return err
	}
	tcp.SetNoDelay(true)
	fd.isConnected = true
	fd.laddr = &TCPAddr{IP: unspecified(fd.family), Port: tcp.LocalPort()}
	if local != nil && len(local.IP) != 0 {
		fd.laddr.(*TCPAddr).IP = local.IP
	}
	fd.raddr = &TCPAddr{IP: ip, Port: remote.Port, Zone: remote.Zone}
	return nil
}

func (fd *netFD) openUDP(local, remote *UDPAddr) error {
	udp, err := syscall.NewUDPPeer()
	if err != nil {
		return os.NewSyscallError("socket", err)
	}
	fd.udp = udp
	var ip IP
	port := 0
	if local != nil {
		ip, port = local.IP, local.Port
	}
	// (A peer that is not bound has no port to receive at, or to be
	// answered at.)
	if err := udp.Bind(engineHost(ip, fd.family), port); err != nil {
		return os.NewSyscallError("bind", err)
	}
	if len(ip) == 0 {
		ip = unspecified(fd.family)
	}
	fd.laddr = &UDPAddr{IP: ip, Port: udp.Port()}
	if remote != nil {
		to := remote.IP
		if len(to) == 0 || to.IsUnspecified() {
			to = loopbackIP(fd.net)
		}
		if err := udp.Connect(to.String(), remote.Port); err != nil {
			return os.NewSyscallError("connect", err)
		}
		fd.isConnected = true
		fd.raddr = &UDPAddr{IP: to, Port: remote.Port, Zone: remote.Zone}
	}
	return nil
}

func (fd *netFD) accept() (*netFD, error) {
	if fd.server == nil {
		return nil, os.NewSyscallError("accept", syscall.EINVAL)
	}
	var tcp *syscall.TCPPeer
	err := fd.wait(nil, &fd.rdeadline, func() (err error) {
		tcp, err = fd.server.Accept()
		return err
	})
	if err != nil {
		return nil, wrapSyscallError("accept", err)
	}
	tcp.SetNoDelay(true)
	host, port := tcp.Remote()
	return &netFD{
		family: fd.family, sotype: fd.sotype, net: fd.net,
		tcp: tcp, isConnected: true,
		laddr: fd.laddr,
		raddr: &TCPAddr{IP: ParseIP(host), Port: port},
	}, nil
}

func (fd *netFD) Close() error {
	if fd.closed.Swap(true) {
		return poll.ErrNetClosing
	}
	var err error
	switch {
	case fd.tcp != nil:
		err = fd.tcp.Close()
	case fd.server != nil:
		err = fd.server.Close()
	case fd.udp != nil:
		err = fd.udp.Close()
	}
	return wrapSyscallError("close", err)
}

func (fd *netFD) Read(p []byte) (n int, err error) {
	switch {
	case fd.tcp != nil:
		err = fd.wait(nil, &fd.rdeadline, func() (err error) {
			n, err = fd.tcp.Read(p)
			return err
		})
		if n == 0 && err == nil && len(p) > 0 {
			return 0, io.EOF
		}
	case fd.udp != nil:
		n, _, err = fd.readFrom(p)
		return n, err
	default:
		err = syscall.EINVAL
	}
	return n, wrapSyscallError("read", err)
}

func (fd *netFD) Write(p []byte) (nn int, err error) {
	switch {
	case fd.tcp != nil:
		for nn < len(p) && err == nil {
			err = fd.wait(nil, &fd.wdeadline, func() error {
				n, err := fd.tcp.Write(p[nn:])
				nn += n
				return err
			})
		}
		if len(p) == 0 {
			_, err = fd.tcp.Write(nil)
		}
	case fd.udp != nil:
		return fd.writeTo(p, nil)
	default:
		err = syscall.EINVAL
	}
	return nn, wrapSyscallError("write", err)
}

func (fd *netFD) closeRead() error {
	return os.NewSyscallError("shutdown", syscall.ENOTSUP)
}

func (fd *netFD) closeWrite() error {
	return os.NewSyscallError("shutdown", syscall.ENOTSUP)
}

func (fd *netFD) dup() (*os.File, error) {
	return nil, os.NewSyscallError("dup", syscall.ENOTSUP)
}

func setDeadline(to *atomic.Int64, t time.Time) {
	if t.IsZero() {
		to.Store(0)
	} else {
		to.Store(t.UnixNano())
	}
}

func (fd *netFD) SetDeadline(t time.Time) error {
	setDeadline(&fd.rdeadline, t)
	setDeadline(&fd.wdeadline, t)
	return nil
}

func (fd *netFD) SetReadDeadline(t time.Time) error {
	setDeadline(&fd.rdeadline, t)
	return nil
}

func (fd *netFD) SetWriteDeadline(t time.Time) error {
	setDeadline(&fd.wdeadline, t)
	return nil
}

// readFrom reads a packet, and returns where it is from as the family of
// the descriptor has addresses.
func (fd *netFD) readFrom(p []byte) (n int, sa syscall.Sockaddr, err error) {
	if fd.udp == nil {
		return 0, nil, os.NewSyscallError("recvfrom", syscall.EINVAL)
	}
	var host string
	var port int
	err = fd.wait(nil, &fd.rdeadline, func() (err error) {
		n, host, port, err = fd.udp.ReadFrom(p)
		return err
	})
	if err != nil {
		return 0, nil, wrapSyscallError("recvfrom", err)
	}
	ip := ParseIP(host)
	if ip4 := ip.To4(); ip4 != nil && fd.family == syscall.AF_INET {
		from := &syscall.SockaddrInet4{Port: port}
		copy(from.Addr[:], ip4)
		return n, from, nil
	}
	from := &syscall.SockaddrInet6{Port: port}
	copy(from.Addr[:], ip.To16())
	return n, from, nil
}

func (fd *netFD) readFromInet4(p []byte, sa *syscall.SockaddrInet4) (n int, err error) {
	n, from, err := fd.readFrom(p)
	if err != nil {
		return 0, err
	}
	switch from := from.(type) {
	case *syscall.SockaddrInet4:
		*sa = *from
	case *syscall.SockaddrInet6:
		sa.Port = from.Port
		copy(sa.Addr[:], from.Addr[12:])
	}
	return n, nil
}

func (fd *netFD) readFromInet6(p []byte, sa *syscall.SockaddrInet6) (n int, err error) {
	n, from, err := fd.readFrom(p)
	if err != nil {
		return 0, err
	}
	switch from := from.(type) {
	case *syscall.SockaddrInet4:
		sa.Port = from.Port
		copy(sa.Addr[:], IP(from.Addr[:]).To16())
	case *syscall.SockaddrInet6:
		*sa = *from
	}
	return n, nil
}

func (fd *netFD) readMsg(p []byte, oob []byte, flags int) (n, oobn, retflags int, sa syscall.Sockaddr, err error) {
	if flags != 0 {
		return 0, 0, 0, nil, os.NewSyscallError("recvmsg", syscall.ENOTSUP)
	}
	n, sa, err = fd.readFrom(p)
	return n, 0, 0, sa, err
}

func (fd *netFD) readMsgInet4(p []byte, oob []byte, flags int, sa *syscall.SockaddrInet4) (n, oobn, retflags int, err error) {
	if flags != 0 {
		return 0, 0, 0, os.NewSyscallError("recvmsg", syscall.ENOTSUP)
	}
	n, err = fd.readFromInet4(p, sa)
	return n, 0, 0, err
}

func (fd *netFD) readMsgInet6(p []byte, oob []byte, flags int, sa *syscall.SockaddrInet6) (n, oobn, retflags int, err error) {
	if flags != 0 {
		return 0, 0, 0, os.NewSyscallError("recvmsg", syscall.ENOTSUP)
	}
	n, err = fd.readFromInet6(p, sa)
	return n, 0, 0, err
}

// writeTo sends a packet to the address, or to the one that the
// descriptor is connected to if sa is nil.
func (fd *netFD) writeTo(p []byte, sa syscall.Sockaddr) (n int, err error) {
	if fd.udp == nil {
		return 0, os.NewSyscallError("sendto", syscall.EINVAL)
	}
	var host string
	var port int
	switch sa := sa.(type) {
	case nil:
		if !fd.isConnected {
			return 0, os.NewSyscallError("sendto", syscall.EDESTADDRREQ)
		}
	case *syscall.SockaddrInet4:
		host, port = IP(sa.Addr[:]).String(), sa.Port
	case *syscall.SockaddrInet6:
		host, port = IP(sa.Addr[:]).String(), sa.Port
	default:
		return 0, os.NewSyscallError("sendto", syscall.EAFNOSUPPORT)
	}
	err = fd.wait(nil, &fd.wdeadline, func() error {
		return fd.udp.WriteTo(p, host, port)
	})
	if err != nil {
		return 0, wrapSyscallError("sendto", err)
	}
	return len(p), nil
}

func (fd *netFD) writeToInet4(p []byte, sa *syscall.SockaddrInet4) (n int, err error) {
	return fd.writeTo(p, sa)
}

func (fd *netFD) writeToInet6(p []byte, sa *syscall.SockaddrInet6) (n int, err error) {
	return fd.writeTo(p, sa)
}

func (fd *netFD) writeMsg(p []byte, oob []byte, sa syscall.Sockaddr) (n int, oobn int, err error) {
	if len(oob) != 0 {
		return 0, 0, os.NewSyscallError("sendmsg", syscall.ENOTSUP)
	}
	n, err = fd.writeTo(p, sa)
	return n, 0, err
}

func (fd *netFD) writeMsgInet4(p []byte, oob []byte, sa *syscall.SockaddrInet4) (n int, oobn int, err error) {
	return fd.writeMsg(p, oob, sa)
}

func (fd *netFD) writeMsgInet6(p []byte, oob []byte, sa *syscall.SockaddrInet6) (n int, oobn int, err error) {
	return fd.writeMsg(p, oob, sa)
}

func setDefaultSockopts(s, family, sotype int, ipv6only bool) error { return nil }

func setDefaultListenerSockopts(s int) error { return nil }

func setDefaultMulticastSockopts(s int) error { return nil }

func setReadBuffer(fd *netFD, bytes int) error { return nil }

func setWriteBuffer(fd *netFD, bytes int) error { return nil }

func setKeepAlive(fd *netFD, keepalive bool) error { return nil }

func setLinger(fd *netFD, sec int) error { return nil }

func setNoDelay(fd *netFD, noDelay bool) error {
	if fd.tcp == nil {
		return syscall.ENOPROTOOPT
	}
	fd.tcp.SetNoDelay(noDelay)
	return nil
}

func setKeepAliveIdle(fd *netFD, d time.Duration) error { return nil }

func setKeepAliveInterval(fd *netFD, d time.Duration) error { return nil }

func setKeepAliveCount(fd *netFD, n int) error { return nil }

// The names of the network are the engine's to look for (its IP), which
// has the system do it: the functions of a C library's resolver, as the
// rest of the package has them.

const cgoAvailable = true

func cgoLookupHost(ctx context.Context, name string) (addrs []string, err error) {
	id, err := syscall.ResolveStart(name)
	if err != nil {
		return nil, newDNSError(err, name, "")
	}
	pause := waitMin
	for {
		addrs, err = syscall.Resolved(id, false)
		if err != syscall.EAGAIN {
			break
		}
		select {
		case <-ctx.Done():
			syscall.Resolved(id, true)
			return nil, newDNSError(mapErr(ctx.Err()), name, "")
		default:
		}
		time.Sleep(pause)
		if pause *= 2; pause > waitMax {
			pause = waitMax
		}
	}
	if err != nil {
		return nil, newDNSError(errNoSuchHost, name, "")
	}
	return addrs, nil
}

func cgoLookupPort(ctx context.Context, network, service string) (port int, err error) {
	return goLookupPort(network, service)
}

func cgoLookupIP(ctx context.Context, network, name string) (addrs []IPAddr, err error) {
	hosts, err := cgoLookupHost(ctx, name)
	if err != nil {
		return nil, err
	}
	for _, host := range hosts {
		ip := ParseIP(host)
		if ip == nil || network == "ip4" && ip.To4() == nil || network == "ip6" && ip.To4() != nil {
			continue
		}
		addrs = append(addrs, IPAddr{IP: ip})
	}
	if len(addrs) == 0 {
		return nil, newDNSError(errNoSuchHost, name, "")
	}
	return addrs, nil
}

func cgoLookupCNAME(ctx context.Context, name string) (cname string, err error) {
	return "", newDNSError(errNoSuchHost, name, "")
}

func cgoLookupPTR(ctx context.Context, addr string) (ptrs []string, err error) {
	return nil, newDNSError(errNoSuchHost, addr, "")
}
