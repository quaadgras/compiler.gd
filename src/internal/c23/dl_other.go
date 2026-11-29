// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !(linux && amd64)

package c23

import (
	"reflect"
	"sync"
)

// dlfcn.h: where the runtime cannot call native code, dlopen fails, as
// for a library not found.

func Dlopen(path *Void, flags int32) *Void { return (*Void)(nil) }
func Dlsym(h, name *Void) *Void            { return (*Void)(nil) }
func Dlclose(h *Void) int32                { return 0 }

var (
	dlMsgOnce sync.Once
	dlMsg     *Void
)

func Dlerror() *Void {
	dlMsgOnce.Do(func() { dlMsg = CString("dynamic loading is not supported by cmd/cc on this platform") })
	return dlMsg
}

func nativeAs(nf nativeFunc, t reflect.Type) any {
	panic("c23: no native code on this platform")
}

func nativeFuncAt(p *Void) *Func   { return nil }
func callbackFuncAt(p *Void) *Func { return nil }
func nativeFuncPtr(fn *Func) *Void { return nil }
