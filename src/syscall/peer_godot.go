// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package syscall

import "sync"

// The network of a program of the engine's is the engine's (see
// engine_godot.go): package net has these, which are its StreamPeerTCP,
// TCPServer, PacketPeerUDP and the names of its IP. None of their
// methods waits: one that has nothing yet is EAGAIN, and its caller asks
// again. An address is the text of one, as the engine has them.

// The states of a TCPPeer.
const (
	PeerNone = iota
	PeerConnecting
	PeerConnected
	PeerError
)

// A TCPPeer is a TCP connection: the engine's StreamPeerTCP.
type TCPPeer struct {
	mu     sync.Mutex
	object variant
	closed bool
}

func newObject(class string) (variant, error) {
	if !engine() {
		return variant{}, ENOSYS
	}
	engineStatic.Lock()
	defer engineStatic.Unlock()
	object := instantiate(class)
	if object.object() == 0 {
		object.free()
		return variant{}, ENOSYS
	}
	return object, nil
}

// NewTCPPeer returns a connection that is yet to be made.
func NewTCPPeer() (*TCPPeer, error) {
	object, err := newObject("StreamPeerTCP")
	if err != nil {
		return nil, err
	}
	return &TCPPeer{object: object}, nil
}

// Bind has the connection be made from the port of the host's address.
func (p *TCPPeer) Bind(host string, port int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return EBADF
	}
	return engineErrno(p.object.call("bind", variantInt(int64(port)), variantString(host)).int())
}

// Connect starts to connect to the address: Status says when it has.
func (p *TCPPeer) Connect(host string, port int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return EBADF
	}
	return engineErrno(p.object.call("connect_to_host", variantString(host), variantInt(int64(port))).int())
}

func (p *TCPPeer) status() int {
	p.object.call("poll").free()
	return int(p.object.call("get_status").int())
}

// Status returns the state of the connection.
func (p *TCPPeer) Status() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return PeerNone
	}
	return p.status()
}

// Read reads what has arrived, up to len(b) bytes: none with no error is
// the end of what the other side sends.
func (p *TCPPeer) Read(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, EBADF
	}
	switch p.status() {
	case PeerConnecting:
		return 0, EAGAIN
	case PeerConnected:
	default:
		return 0, nil
	}
	n := p.object.call("get_available_bytes").int()
	if n == 0 {
		return 0, EAGAIN
	}
	if len(b) == 0 {
		return 0, nil
	}
	if n > int64(len(b)) {
		n = int64(len(b))
	}
	result := p.object.call("get_partial_data", variantInt(n))
	defer result.free()
	code, data := result.index(0), result.index(1)
	defer data.free()
	if err := code.int(); err != gdOK && err != gdErrFileEOF {
		return 0, ECONNRESET
	}
	got := data.bytes(b)
	if got == 0 {
		return 0, EAGAIN
	}
	return got, nil
}

// Write writes what there is room for of b.
func (p *TCPPeer) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, EBADF
	}
	switch p.status() {
	case PeerConnecting:
		return 0, EAGAIN
	case PeerConnected:
	default:
		return 0, EPIPE
	}
	if len(b) == 0 {
		return 0, nil
	}
	if len(b) > 1<<16 {
		b = b[:1<<16]
	}
	result := p.object.call("put_partial_data", variantBytes(b))
	defer result.free()
	code, sent := result.index(0), result.index(1)
	if code.int() != gdOK {
		return 0, EPIPE
	}
	if n := int(sent.int()); n > 0 {
		return n, nil
	}
	return 0, EAGAIN
}

// SetNoDelay has what is written be sent at once, or with what is
// written next.
func (p *TCPPeer) SetNoDelay(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed && p.status() == PeerConnected {
		p.object.call("set_no_delay", variantBool(on)).free()
	}
}

// LocalPort returns the port that the connection is made from.
func (p *TCPPeer) LocalPort() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0
	}
	return int(p.object.call("get_local_port").int())
}

// Remote returns the address that the connection is to.
func (p *TCPPeer) Remote() (host string, port int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return "", 0
	}
	return p.object.call("get_connected_host").string(), int(p.object.call("get_connected_port").int())
}

// Close ends the connection.
func (p *TCPPeer) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return EBADF
	}
	p.closed = true
	p.object.call("disconnect_from_host").free()
	p.object.free()
	p.object = variant{}
	return nil
}

// A TCPServer has the connections that are made to a port: the engine's
// TCPServer.
type TCPServer struct {
	mu     sync.Mutex
	object variant
	closed bool
}

// ListenTCP has the connections to the port of the host's address (all
// of the machine's for "*"), a port of the system's choice for zero.
func ListenTCP(host string, port int) (*TCPServer, error) {
	object, err := newObject("TCPServer")
	if err != nil {
		return nil, err
	}
	if code := object.call("listen", variantInt(int64(port)), variantString(host)).int(); code != gdOK {
		object.free()
		if err := engineErrno(code); err != EIO {
			return nil, err
		}
		return nil, EADDRINUSE
	}
	return &TCPServer{object: object}, nil
}

// Port returns the port that the connections are made to.
func (s *TCPServer) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0
	}
	return int(s.object.call("get_local_port").int())
}

// Accept returns a connection that was made.
func (s *TCPServer) Accept() (*TCPPeer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, EBADF
	}
	if !s.object.call("is_connection_available").bool() {
		return nil, EAGAIN
	}
	peer := s.object.call("take_connection")
	if peer.object() == 0 {
		peer.free()
		return nil, EAGAIN
	}
	return &TCPPeer{object: peer}, nil
}

// Close has no more connections be made.
func (s *TCPServer) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return EBADF
	}
	s.closed = true
	s.object.call("stop").free()
	s.object.free()
	s.object = variant{}
	return nil
}

// A UDPPeer sends and receives packets: the engine's PacketPeerUDP.
type UDPPeer struct {
	mu     sync.Mutex
	object variant
	closed bool
}

// NewUDPPeer returns a peer that is yet to have a port.
func NewUDPPeer() (*UDPPeer, error) {
	object, err := newObject("PacketPeerUDP")
	if err != nil {
		return nil, err
	}
	return &UDPPeer{object: object}, nil
}

// Bind has the peer receive the packets that are sent to the port of the
// host's address, as ListenTCP has them.
func (p *UDPPeer) Bind(host string, port int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return EBADF
	}
	if code := p.object.call("bind", variantInt(int64(port)), variantString(host)).int(); code != gdOK {
		if err := engineErrno(code); err != EIO {
			return err
		}
		return EADDRINUSE
	}
	return nil
}

// Connect has the peer send to the address and receive from it only.
func (p *UDPPeer) Connect(host string, port int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return EBADF
	}
	return engineErrno(p.object.call("connect_to_host", variantString(host), variantInt(int64(port))).int())
}

// Port returns the port that the peer has.
func (p *UDPPeer) Port() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0
	}
	return int(p.object.call("get_local_port").int())
}

// ReadFrom reads a packet that has arrived, and where it is from: what
// of it b has no room for is lost.
func (p *UDPPeer) ReadFrom(b []byte) (n int, host string, port int, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, "", 0, EBADF
	}
	if p.object.call("get_available_packet_count").int() <= 0 {
		return 0, "", 0, EAGAIN
	}
	packet := p.object.call("get_packet")
	defer packet.free()
	n = packet.bytes(b)
	if n > len(b) {
		n = len(b)
	}
	return n, p.object.call("get_packet_ip").string(), int(p.object.call("get_packet_port").int()), nil
}

// WriteTo sends a packet to the address, or to the one of Connect if
// host is empty.
func (p *UDPPeer) WriteTo(b []byte, host string, port int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return EBADF
	}
	if host != "" {
		if code := p.object.call("set_dest_address", variantString(host), variantInt(int64(port))).int(); code != gdOK {
			return engineErrno(code)
		}
	}
	switch code := p.object.call("put_packet", variantBytes(b)).int(); code {
	case gdOK:
		return nil
	case gdErrBusy:
		return EAGAIN
	default:
		if err := engineErrno(code); err != EIO {
			return err
		}
		return EHOSTUNREACH
	}
}

// Close has the peer's port be free.
func (p *UDPPeer) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return EBADF
	}
	p.closed = true
	p.object.call("close").free()
	p.object.free()
	p.object = variant{}
	return nil
}

// ResolveStart has the engine look for the addresses of a name: the
// result is what Resolved is asked with.
func ResolveStart(name string) (id int, err error) {
	if !engine() {
		return 0, ENOSYS
	}
	engineStatic.Lock()
	defer engineStatic.Unlock()
	id = int(singleton("IP").call("resolve_hostname_queue_item", variantString(name)).int())
	if id < 0 {
		return 0, EAGAIN
	}
	return id, nil
}

// Resolved returns the addresses of a name of ResolveStart, EAGAIN while
// they are looked for (the name is then to be asked for again) and
// ENOENT if it has none. With drop, the name is not asked for again.
func Resolved(id int, drop bool) (addrs []string, err error) {
	engineStatic.Lock()
	defer engineStatic.Unlock()
	ip := singleton("IP")
	const waiting, done = 1, 2
	status := ip.call("get_resolve_item_status", variantInt(int64(id))).int()
	if status == waiting && !drop {
		return nil, EAGAIN
	}
	if status == done {
		list := ip.call("get_resolve_item_addresses", variantInt(int64(id)))
		addrs = list.strings()
		list.free()
	}
	ip.call("erase_resolve_item", variantInt(int64(id))).free()
	if len(addrs) == 0 {
		return nil, ENOENT
	}
	return addrs, nil
}

// SystemCertificates returns the certificates that the system trusts, in
// PEM, as the engine has them (its OS.get_system_ca_certificates), which
// is none for a system that it does not know the certificates of.
func SystemCertificates() string {
	if !engine() {
		return ""
	}
	engineStatic.Lock()
	defer engineStatic.Unlock()
	return singleton("OS").call("get_system_ca_certificates").string()
}
