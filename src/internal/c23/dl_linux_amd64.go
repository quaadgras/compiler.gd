// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"fmt"
	"math"
	"reflect"
	"sync"
	"unsafe"
)

// dlfcn.h, and calls of what dlsym gives, by the System V convention
// (runtime/cnative.go, runtime/cdl.go).
//
// A pointer that dlsym returns is a C pointer to a Func whose function
// is a nativeFunc. A call through it is through FuncOf[F], as any call
// through a C function pointer is, F being the type of the call: the
// function that FuncOf returns puts the arguments where the convention
// has them for F's parameters and calls the native code. The pointers
// that the arguments hold are passed as cgo passes Go's: the native
// code may use them until it returns, and what it keeps of them after
// is the program's to know of.

// nativeFrame is runtime's cNativeFrame.
type nativeFrame struct {
	fn       uintptr
	ints     [6]uintptr
	floats   [8]uint64
	nfloat   uintptr
	stackp   *uintptr
	nstack   uintptr
	stacktop uintptr
	r0, r1   uintptr
	f0, f1   uint64
	foreign  uintptr
	tls      uintptr
	fixedTLS uintptr
	gofs     uintptr
	sigblock uint64
	sigold   uint64
}

//go:linkname nativeCall runtime.c23NativeCall
//go:noescape
func nativeCall(f *nativeFrame)

//go:linkname rtDlopen runtime.c23Dlopen
func rtDlopen(path *byte, mode int32) uintptr

//go:linkname rtDlsym runtime.c23Dlsym
func rtDlsym(handle uintptr, name *byte) uintptr

//go:linkname rtDlclose runtime.c23Dlclose
func rtDlclose(handle uintptr) int32

//go:linkname rtDlerror runtime.c23Dlerror
func rtDlerror() *byte

// addrOf is the address that C's pointer p is, which native code is
// given: without the bits that no address has (cEnd, cPoison).
func addrOf(p unsafe.Pointer) uintptr { return Addr((*Void)(p)) &^ (1<<54 | 1<<55) }

// Dlopen is dlopen(3). The handle is the native library's, which C
// only gives back to dlsym and dlclose.
//
//go:nocheckptr
func Dlopen(path *Void, flags int32) *Void {
	var p *byte
	if path != nil {
		p = (*byte)(unsafe.Pointer(addrOf(unsafe.Pointer(path))))
		_ = StringAt(path) // a C string, whole in its object
	}
	h := rtDlopen(p, flags)
	return (*Void)(unsafe.Pointer(h))
}

// Dlsym is dlsym(3): a C pointer to the function, which the program
// calls through as it calls any (FuncOf).
//
//go:nocheckptr
func Dlsym(h, name *Void) *Void {
	_ = StringAt(name)
	a := rtDlsym(uintptr(unsafe.Pointer(h)), (*byte)(unsafe.Pointer(addrOf(unsafe.Pointer(name)))))
	if a == 0 {
		return nil
	}
	return NewFunc(nativeFunc{a})
}

// Dlclose is dlclose(3).
//
//go:nocheckptr
func Dlclose(h *Void) int32 { return rtDlclose(uintptr(unsafe.Pointer(h))) }

// Dlerror is dlerror(3): a copy, in C's memory, of what the native
// libc says.
//
//go:nocheckptr
func Dlerror() *Void {
	p := rtDlerror()
	if p == nil {
		return nil
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return CString(string(unsafe.Slice(p, n)))
}

// nativeAs returns the function of type F that calls nf.
func nativeAs[F any](nf nativeFunc) F {
	t := reflect.TypeFor[F]()
	key := nativeKey{nf.addr, t}
	if f, ok := nativeFuncs.Load(key); ok {
		return f.(F)
	}
	plan := planOf(t)
	f := reflect.MakeFunc(t, func(args []reflect.Value) []reflect.Value {
		return plan.call(nf.addr, args)
	}).Interface().(F)
	nativeFuncs.Store(key, f)
	return f
}

type nativeKey struct {
	addr uintptr
	t    reflect.Type
}

// nativeFuncs are the functions that nativeAs made.
var nativeFuncs sync.Map

// A nativePlan is how a call of a function of a type passes its
// arguments and takes its result.
type nativePlan struct {
	t        reflect.Type
	params   []reflect.Type
	variadic bool
	result   reflect.Type // or nil
}

func planOf(t reflect.Type) *nativePlan {
	p := &nativePlan{t: t, variadic: t.IsVariadic()}
	for i := 0; i < t.NumIn(); i++ {
		p.params = append(p.params, t.In(i))
	}
	if t.NumOut() > 1 {
		panic(fmt.Sprintf("c23: a native function of type %v returns more than one value", t))
	}
	if t.NumOut() == 1 {
		p.result = t.Out(0)
	}
	return p
}

// call calls the native function at fn with args.
//
//go:nocheckptr
func (p *nativePlan) call(fn uintptr, args []reflect.Value) []reflect.Value {
	var f nativeFrame
	f.fn = fn
	f.foreign = 1
	var stack []uintptr
	ni, nf := 0, 0
	putInt := func(v uintptr) {
		if ni < len(f.ints) {
			f.ints[ni] = v
			ni++
		} else {
			stack = append(stack, v)
		}
	}
	putFloat := func(bits uint64) {
		if nf < len(f.floats) {
			f.floats[nf] = bits
			nf++
		} else {
			stack = append(stack, uintptr(bits))
		}
	}
	var put func(v reflect.Value, variadic bool)
	put = func(v reflect.Value, variadic bool) {
		switch v.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			putInt(uintptr(v.Int()))
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			putInt(uintptr(v.Uint()))
		case reflect.Bool:
			if v.Bool() {
				putInt(1)
			} else {
				putInt(0)
			}
		case reflect.Float32:
			if variadic {
				// A float argument of a variadic call is a double.
				putFloat(math.Float64bits(v.Float()))
			} else {
				putFloat(uint64(math.Float32bits(float32(v.Float()))))
			}
		case reflect.Float64:
			putFloat(math.Float64bits(v.Float()))
		case reflect.Pointer, reflect.UnsafePointer:
			if fp, ok := v.Interface().(*Void); ok && fp != nil && funcs.is(unsafe.Pointer(fp), funcType) {
				// A C pointer to a function: native code calls
				// through it, which a function of the
				// program's cannot be called by yet; one that
				// dlsym gave is its address.
				if nf2, ok := (*Func)(unsafe.Pointer(fp)).f.(nativeFunc); ok {
					putInt(nf2.addr)
					return
				}
				panic("c23: a pointer to a function of the program's passed to native code")
			}
			putInt(addrOf(v.UnsafePointer()))
		case reflect.Interface:
			if v.IsNil() {
				putInt(0)
				return
			}
			put(v.Elem(), true)
		default:
			panic(fmt.Sprintf("c23: a %v passed to native code (%v)", v.Type(), p.t))
		}
	}
	for i, a := range args {
		if p.variadic && i == len(args)-1 {
			for j := 0; j < a.Len(); j++ {
				put(a.Index(j), true)
			}
			continue
		}
		put(a, false)
	}
	if len(stack) > 0 {
		f.stackp = &stack[0]
		f.nstack = uintptr(len(stack))
	}
	f.nfloat = uintptr(nf)
	nativeCall(&f)
	keep(args)
	if p.result == nil {
		return nil
	}
	r := reflect.New(p.result).Elem()
	switch p.result.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		r.SetInt(int64(f.r0)) // SetInt truncates to the type
		r.SetInt(r.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		r.SetUint(uint64(f.r0))
	case reflect.Bool:
		r.SetBool(f.r0&0xff != 0)
	case reflect.Float32:
		r.SetFloat(float64(math.Float32frombits(uint32(f.f0))))
	case reflect.Float64:
		r.SetFloat(math.Float64frombits(f.f0))
	case reflect.Pointer, reflect.UnsafePointer:
		*(*uintptr)(r.Addr().UnsafePointer()) = f.r0
	default:
		panic(fmt.Sprintf("c23: a native function returns a %v (%v)", p.result, p.t))
	}
	return []reflect.Value{r}
}

// keep keeps args alive until here: what the native code was given.
//
//go:noinline
func keep(args []reflect.Value) {}
