// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package poll

import (
	c23 "internal/c23"
	"time"
)

const POLLNVAL = 0x20

// Poll is poll: fds is an array of n struct pollfd {int fd; short
// events; short revents;}; timeout is in milliseconds, -1 for none.
func Poll(fds *c23.Void, n uint64, timeout int32) int32 {
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(time.Duration(timeout) * time.Millisecond)
	}
	return pollUntil(fds, n, deadline, timeout == 0)
}

// Ppoll is ppoll: timeout is a struct timespec, or null for none. The
// signal mask is not changed while it waits.
func Ppoll(fds *c23.Void, n uint64, ts, sigmask *c23.Void) int32 {
	var deadline time.Time
	now := false
	if c23.Addr(ts) != 0 {
		sec, nsec := int64(c23.Load64(ts)), c23.LoadLong(c23.Add(ts, 8))
		if sec < 0 || nsec < 0 || nsec >= 1e9 {
			c23.SetErrno(c23.EINVAL)
			return -1
		}
		d := time.Duration(sec)*time.Second + time.Duration(nsec)
		now = d == 0
		deadline = time.Now().Add(d)
	}
	return pollUntil(fds, n, deadline, now)
}

// pollUntil polls until a descriptor is ready, the deadline (if not
// zero) passes, or at once if now. A descriptor of native code's (one
// that a library that dlopen loaded opened: c23.NativeFd) is polled by
// the system: all of them in one wait if there are only those, and
// between waits for the program's every few milliseconds if not.
func pollUntil(fds *c23.Void, n uint64, deadline time.Time, now bool) int32 {
	var native []c23.NativePollFd
	var nativeAt []uint64
	mine := false
	for i := range n {
		p := c23.Add(fds, int(8*i))
		fd := int32(c23.Load32(p))
		if fd < 0 || c23.FdFile(fd) != nil {
			mine = mine || fd >= 0
			continue
		}
		if c23.NativeFd(fd) {
			native = append(native, c23.NativePollFd{Fd: fd, Events: int16(c23.Load16(c23.Add(p, 4)))})
			nativeAt = append(nativeAt, i)
		}
	}
	pollNative := func(d time.Duration) int32 {
		if len(native) == 0 {
			return 0
		}
		if _, e := c23.NativePoll(native, d); e != 0 {
			return 0
		}
		count := int32(0)
		for j, i := range nativeAt {
			c23.Store16(c23.Add(fds, int(8*i)+6), uint16(native[j].Revents))
			if native[j].Revents != 0 {
				count++
			}
		}
		return count
	}
	for {
		ch := c23.PollWait()
		count := int32(0)
		for i := range n {
			p := c23.Add(fds, int(8*i))
			fd := int32(c23.Load32(p))
			events := int16(c23.Load16(c23.Add(p, 4)))
			var rev int16
			if fd >= 0 {
				if of := c23.FdFile(fd); of != nil {
					rev = of.Ready() & (events | c23.POLLERR | c23.POLLHUP)
				} else if c23.NativeFd(fd) {
					continue // pollNative's
				} else {
					rev = POLLNVAL
				}
			}
			c23.Store16(c23.Add(p, 6), uint16(rev))
			if rev != 0 {
				count++
			}
		}
		if !mine && count == 0 && !now && len(native) > 0 {
			// Native code's only: the system waits.
			d := time.Duration(-1)
			if !deadline.IsZero() {
				d = max(time.Until(deadline), 0)
			}
			return pollNative(d)
		}
		count += pollNative(0)
		if count > 0 || now || !deadline.IsZero() && !time.Now().Before(deadline) {
			return count
		}
		wait := deadline
		if len(native) > 0 {
			if soon := time.Now().Add(4 * time.Millisecond); wait.IsZero() || soon.Before(wait) {
				wait = soon
			}
		}
		c23.WaitUntil(ch, wait)
	}
}
