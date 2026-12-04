// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && (386 || amd64 || arm || arm64 || loong64 || mips64 || mips64le || ppc64 || ppc64le || riscv64 || s390x)

package runtime

import (
	"internal/runtime/atomic"
	"unsafe"
)

// rtVvarLo is where the vdso's data begins, the mappings that the
// system names [vvar...] and puts right below the vdso; 0 before it was
// looked for, 1 if it could not be found.
var rtVvarLo atomic.Uintptr

// rtVdsoOwned reports whether a is an address of the vdso, or of its
// data, which the system maps below it: the process's own, as its first
// stack is (rtProcOwned).
//
// The data's mappings are found once, in /proc/self/maps: they are
// made when the program starts and stay. What is below them is not the
// vdso's: the system puts what the program maps next there (a shared
// file's pages, a thread's stack). Without /proc the data is taken to
// be the 256 KB below the vdso, which is more than any system's.
func rtVdsoOwned(a uintptr) bool {
	const data = 256 << 10
	if vdsoLoadStart == 0 || a < vdsoLoadStart-data || a >= vdsoLoadEnd+physPageSize {
		return false
	}
	if a >= vdsoLoadStart {
		return true
	}
	lo := rtVvarLo.Load()
	if lo == 0 {
		lo = rtVvarFind()
		rtVvarLo.Store(lo)
	}
	if lo == 1 {
		return true
	}
	return a >= lo
}

// rtVvarFind reads /proc/self/maps for the mappings named [vvar...]
// that end where the vdso begins, one after the other, and returns
// where the lowest begins: the vdso's own start if there are none, 1 if
// the file cannot be read.
func rtVvarFind() uintptr {
	fd := open(&[]byte("/proc/self/maps\x00")[0], _O_RDONLY|_O_CLOEXEC, 0)
	if fd < 0 {
		return 1
	}
	// Each line is "start-end perms offset dev inode   name". The
	// mappings are in order of address, so the data's are the run of
	// [vvar lines whose last ends at the vdso.
	const name = "[vvar"
	var buf [512]byte
	var (
		field      int     // 0: start, 1: end, 2: the rest of the line
		start, end uintptr // of the line
		match      int     // bytes of name matched, -1 once the line's name is another
		run        uintptr // where the run of [vvar lines began, 0 if the last line was none
		runEnd     uintptr
		found      uintptr
	)
	for {
		n := read(fd, noescape(unsafe.Pointer(&buf[0])), int32(len(buf)))
		if n <= 0 {
			break
		}
		for _, c := range buf[:n] {
			switch {
			case c == '\n':
				if match == len(name) {
					if run == 0 || runEnd != start {
						run = start
					}
					runEnd = end
					if end == vdsoLoadStart {
						found = run
					}
				} else {
					run = 0
				}
				field, start, end, match = 0, 0, 0, 0
			case field == 0 && c == '-':
				field = 1
			case field == 1 && c == ' ':
				field = 2
			case field < 2:
				var d uintptr
				switch {
				case '0' <= c && c <= '9':
					d = uintptr(c - '0')
				case 'a' <= c && c <= 'f':
					d = uintptr(c-'a') + 10
				}
				if field == 0 {
					start = start<<4 | d
				} else {
					end = end<<4 | d
				}
			case match == len(name), match < 0:
			case c == name[match]:
				match++
			case match > 0 || c == '/':
				match = -1 // (a file's name may have [vvar in it)
			}
		}
	}
	closefd(fd)
	if found != 0 {
		return found
	}
	return vdsoLoadStart
}
