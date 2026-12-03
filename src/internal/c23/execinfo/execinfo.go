// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package execinfo is glibc's execinfo.h: the functions that a program
// is in, as Go's runtime walks them.
package execinfo

import (
	c23 "internal/c23"
	"runtime"
	"strconv"
	"unsafe"
)

// Backtrace is backtrace: the addresses of the functions that the
// program is in, the caller first, in the size words at buffer.
// The words are the program's: each is stored as a pointer of C's is,
// in what buffer points into, and a buffer that does not have size of
// them is a fault.
func Backtrace(buffer *c23.Void, size int32) int32 {
	if size <= 0 {
		return 0
	}
	pcs := make([]uintptr, size)
	n := runtime.Callers(2, pcs)
	for i := range n {
		c23.PokePtr(c23.Add(buffer, i*int(c23.WordSize)), c23.FromInt(pcs[i]))
	}
	return int32(n)
}

// lines are the functions at the size addresses at buffer, one a line:
// "function (file:line)". The addresses are read as far as what buffer
// points into goes.
func lines(buffer *c23.Void, size int32) []string {
	if size <= 0 {
		return nil
	}
	var ls []string
	for i := range int(size) {
		p := c23.PeekPtr(c23.Add(buffer, i*int(c23.WordSize)))
		frames := runtime.CallersFrames([]uintptr{c23.Addr(p)})
		for {
			f, more := frames.Next()
			ls = append(ls, f.Function+" ("+f.File+":"+strconv.Itoa(f.Line)+")")
			if !more {
				break
			}
		}
	}
	return ls
}

// BacktraceSymbols is backtrace_symbols: an array of the lines, which
// free takes back.
func BacktraceSymbols(buffer *c23.Void, size int32) *c23.Void {
	ls := lines(buffer, size)
	w := int(c23.WordSize)
	arr := c23.NewArray[unsafe.Pointer](uintptr((len(ls) + 1) * w))
	for i, l := range ls {
		c23.PokePtr(c23.Add(arr, i*w), c23.CString(l))
	}
	c23.PokePtr(c23.Add(arr, len(ls)*w), nil)
	return arr
}

// BacktraceSymbolsFd is backtrace_symbols_fd: the lines, written to fd.
func BacktraceSymbolsFd(buffer *c23.Void, size int32, fd int32) {
	of := c23.FdFile(fd)
	if of == nil || of.F == nil {
		return
	}
	for _, l := range lines(buffer, size) {
		of.F.WriteString(l + "\n")
	}
}
