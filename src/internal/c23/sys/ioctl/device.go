// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ioctl

import c23 "internal/c23"

// deviceIoctl is ioctl of a device, for the requests whose memory has no
// pointers in it: an event device's, a joystick's, a HID device's, and of
// a video device those that capture to mapped memory. Others fail with
// ENOTTY: the system would read and write through pointers that nothing
// checks.
func deviceIoctl(fd int32, req uint64, va []any) int32 {
	dir, typ, nr, size := req>>30&3, byte(req>>8), req&0xff, uintptr(req>>16&0x3fff)
	ok := false
	ints := false // its argument is an integer
	switch typ {
	case 'E':
		ok = nr < 0x90 || nr == 0x90 || nr == 0x91 || nr >= 0xa0
		ints = nr == 0x90 || nr == 0x91 || nr == 0x81 // EVIOCGRAB, EVIOCREVOKE, EVIOCRMFF: an int
		if nr == 0x80 && size >= 24 {
			// EVIOCSFF: a waveform of the program's own has a pointer.
			if p := c23.VaArg[*c23.Void](c23.VaStart(va)); c23.Load16(p) == 0x51 && c23.Load16(c23.Add(p, 16)) == 0x5d {
				ok = false
			}
		}
	case 'H', 'j':
		ok = true
	case 'V':
		switch nr {
		case 0, 2, 4, 5, 8, 18, 19, 21, 22, 74, 75: // QUERYCAP ENUM_FMT G_FMT S_FMT REQBUFS STREAMON STREAMOFF G_PARM S_PARM ENUM_FRAMESIZES ENUM_FRAMEINTERVALS
			ok = true
			if nr == 4 || nr == 5 {
				// (A format of an overlay's has pointers.)
				ok = c23.Load32(c23.VaArg[*c23.Void](c23.VaStart(va))) == 1
			}
		case 9, 15, 17: // QUERYBUF QBUF DQBUF: of memory that is mapped
			ok = size >= 64 && c23.Load32(c23.Add(c23.VaArg[*c23.Void](c23.VaStart(va)), 60)) == 1
		}
	}
	if !ok || len(va) == 0 {
		c23.SetErrno(c23.ENOTTY)
		return -1
	}
	if ints || dir == 0 || size == 0 {
		return c23.DeviceIoctlInt(fd, req, c23.ToInt64(va[0]))
	}
	return c23.DeviceIoctl(fd, req, c23.VaArg[*c23.Void](c23.VaStart(va)), size, dir&2 != 0)
}
