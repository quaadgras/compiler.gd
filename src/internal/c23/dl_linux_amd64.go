// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package c23

import (
	"fmt"
	"internal/abi"
	"math"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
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
// given: without the bits that no address has (cEnd, cPoison). A
// negative integer that C keeps in a pointer ((void *)-1, MAP_FAILED)
// has no such bits added (runtime.c23IntPtr): it is given as it is, as
// the compiler converts it to an integer.
func addrOf(p unsafe.Pointer) uintptr {
	a := Addr((*Void)(p))
	if int(a) < 0 {
		return a
	}
	return a &^ (1<<54 | 1<<55)
}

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

// Dlsym is dlsym(3): the function's address, which the program calls
// through as it calls any C pointer to a function (FuncOf, nativeFuncAt).
//
//go:nocheckptr
func Dlsym(h, name *Void) *Void {
	_ = StringAt(name)
	a := rtDlsym(uintptr(unsafe.Pointer(h)), (*byte)(unsafe.Pointer(addrOf(unsafe.Pointer(name)))))
	if a != 0 {
		nativeNames.LoadOrStore(a, string(StringAt(name)))
	}
	return (*Void)(unsafe.Pointer(a))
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

// nativeAs returns the function of type t that calls nf.
func nativeAs(nf nativeFunc, t reflect.Type) any {
	key := nativeKey{nf.addr, t}
	if f, ok := nativeFuncs.Load(key); ok {
		return f
	}
	plan := planOf(t)
	var how callHow
	if name, ok := nativeNames.Load(nf.addr); ok {
		how = howOf(name.(string))
	}
	var f any
	if kinds, resFloat, ok := plan.words(); ok {
		addr := nf.addr
		if v, ok := reflectMakeFuncWords(t, func(w [maxWordArgs]uint64, p [maxWordArgs]unsafe.Pointer) uint64 {
			return callWords(addr, how, kinds, resFloat, &w, &p)
		}); ok {
			f = v.Interface()
		}
	}
	if f == nil {
		f = reflect.MakeFunc(t, func(args []reflect.Value) []reflect.Value {
			return plan.call(nf.addr, how, args)
		}).Interface()
	}
	nativeFuncs.Store(key, f)
	return f
}

// Most calls of native code are of functions whose parameters and
// result are integers, floats and pointers: OpenGL's, Xlib's. Those
// are called with their arguments as words (reflect.makeFuncWords),
// which callWords puts where the native convention has them: nothing is
// made a reflect.Value, and nothing is allocated. The others (variadic
// ones, those of more parameters than maxWordArgs) are called through
// reflect.MakeFunc and nativePlan.call, which does the same.

// maxWordArgs is reflect's.
const maxWordArgs = 16

//go:linkname reflectMakeFuncWords reflect.makeFuncWords
func reflectMakeFuncWords(t reflect.Type, fn func(w [maxWordArgs]uint64, p [maxWordArgs]unsafe.Pointer) uint64) (reflect.Value, bool)

// A wordKind is what a parameter that is a word is to the native
// convention.
type wordKind uint8

const (
	wordInt wordKind = iota
	wordFloat
	wordPtr
)

// words returns the kinds of the parameters of a function that is
// called with words, and whether its result is a float: ok is false if
// it is not such a function.
func (p *nativePlan) words() (kinds []wordKind, resFloat, ok bool) {
	if p.variadic || len(p.params) > maxWordArgs {
		return nil, false, false
	}
	kindOf := func(t reflect.Type) (wordKind, bool) {
		switch t.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
			reflect.Bool:
			return wordInt, true
		case reflect.Float32, reflect.Float64:
			return wordFloat, true
		case reflect.Pointer, reflect.UnsafePointer:
			return wordPtr, true
		}
		return 0, false
	}
	for _, t := range p.params {
		k, ok := kindOf(t)
		if !ok {
			return nil, false, false
		}
		kinds = append(kinds, k)
	}
	if p.result != nil {
		k, ok := kindOf(p.result)
		if !ok {
			return nil, false, false
		}
		resFloat = k == wordFloat
	}
	return kinds, resFloat, true
}

// callWords calls the native function at fn with the arguments in w
// and, those that are pointers, in ps, as nativePlan.call does with
// Values, and returns its result as a word.
//
//go:nocheckptr
func callWords(fn uintptr, how callHow, kinds []wordKind, resFloat bool, w *[maxWordArgs]uint64, ps *[maxWordArgs]unsafe.Pointer) uint64 {
	var f nativeFrame
	f.fn = fn
	f.foreign = 1
	var stack [maxWordArgs]uintptr
	var ptrs [maxWordArgs]unsafe.Pointer
	ni, nf, ns, np := 0, 0, 0, 0
	var unions []unionArg
	callback := false
	for i, k := range kinds {
		v := uintptr(w[i])
		switch k {
		case wordFloat:
			if nf < len(f.floats) {
				f.floats[nf] = w[i]
				nf++
				continue
			}
			stack[ns] = v
			ns++
			continue
		case wordPtr:
			a := ps[i]
			if a != nil {
				if u, ok := unionsAt(a); ok {
					unions = append(unions, u)
				}
				if callbackFuncAt((*Void)(a)) != nil {
					callback = true
				} else {
					ptrs[np] = a
					np++
				}
			}
			v = addrOf(a)
		}
		if ni < len(f.ints) {
			f.ints[ni] = v
			ni++
		} else {
			stack[ns] = v
			ns++
		}
	}
	if ns > 0 {
		f.stackp = &stack[0]
		f.nstack = uintptr(ns)
	}
	f.nfloat = uintptr(nf)
	if how&keeps != 0 || callback {
		retain(ptrs[:np])
	}
	for _, u := range unions {
		u.toBytes()
	}
	nativeCall(&f)
	for _, u := range unions {
		u.fromBytes()
	}
	runtime.KeepAlive(ps)
	if how&procAddr != 0 && f.r0 != 0 && np > 0 {
		nativeNames.LoadOrStore(f.r0, string(StringAt((*Void)(ptrs[np-1]))))
	}
	if resFloat {
		return f.f0
	}
	return uint64(f.r0)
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
func (p *nativePlan) call(fn uintptr, how callHow, args []reflect.Value) []reflect.Value {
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
	var ptrs []unsafe.Pointer
	var unions []unionArg
	callback := false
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
			a := v.UnsafePointer()
			if a != nil {
				if u, ok := unionsAt(a); ok {
					unions = append(unions, u)
				}
			}
			if a != nil {
				if callbackFuncAt((*Void)(a)) != nil {
					// A callback, which native code keeps:
					// what it is given with it is its own.
					callback = true
				} else {
					ptrs = append(ptrs, a)
				}
			}
			putInt(addrOf(a))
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
	if how&keeps != 0 || callback {
		retain(ptrs)
	}
	for _, u := range unions {
		u.toBytes()
	}
	nativeCall(&f)
	for _, u := range unions {
		u.fromBytes()
	}
	keep(args)
	if how&procAddr != 0 && f.r0 != 0 && len(ptrs) > 0 {
		// A function that a GetProcAddress gives is named by
		// the string that it was given, the last pointer.
		nativeNames.LoadOrStore(f.r0, string(StringAt((*Void)(ptrs[len(ptrs)-1]))))
	}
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

// Native code keeps some of what it is given past the call: a Wayland
// proxy's listener and its data, a libdecor frame's, an input context's
// callbacks, a debug messenger's (the survey of Godot's Linux code is in
// doc/gd/cc.md). C's memory is the collector's, which does not see what
// native code keeps: what such a call is given is kept alive until the
// program exits (retain). Which calls those are is said by their name
// (howOf), or by what they are given: a call given one of the program's
// functions keeps it, to call it back, and what is given with it, its
// data (pa_context_set_state_callback, glDebugMessageCallback). Calls
// that copy what they are given (pa_stream_write, XChangeProperty,
// glBufferData) keep nothing.

// nativeNames are the names of native functions: dlsym's, and those that
// a GetProcAddress gave: uintptr -> string.
var nativeNames sync.Map

// A callHow says what a native function does with its arguments.
type callHow uint8

const (
	keeps    callHow = 1 << iota // keeps what its pointers point to
	procAddr                     // returns the function that its last pointer names
)

// howOf says how the native function name treats its arguments.
func howOf(name string) callHow {
	switch name {
	case "wl_proxy_add_listener", "wl_proxy_add_dispatcher", "wl_proxy_set_user_data",
		"libdecor_new", "libdecor_decorate",
		"XCreateIC", "XSetICValues", "XSetIMValues", "XRegisterIMInstantiateCallback",
		"vkCreateDebugUtilsMessengerEXT", "vkCreateDebugReportCallbackEXT":
		return keeps
	case "eglGetProcAddress", "glXGetProcAddress", "glXGetProcAddressARB",
		"vkGetInstanceProcAddr", "vkGetDeviceProcAddr":
		return procAddr
	}
	return 0
}

var (
	retainedLock sync.Mutex
	retained     = map[unsafe.Pointer]struct{}{}
)

// retain keeps what ptrs point to alive until the program exits.
func retain(ptrs []unsafe.Pointer) {
	retainedLock.Lock()
	for _, p := range ptrs {
		retained[p] = struct{}{}
	}
	retainedLock.Unlock()
}

// keep keeps args alive until here: what the native code was given.
//
//go:noinline
func keep(args []reflect.Value) {}

// Callbacks: a C pointer to a function of the program's is, here, the
// address of an entry point that the runtime made for it
// (runtime.c23NewCallback), by which native code calls it as a C
// function of its type: the arguments are taken where the convention
// has them, the function called, and its result put back. So it is one
// that native code can call wherever it finds it: an argument, a member
// of a struct (a z_stream's allocator, a table of listeners), what a
// callback returns. The entry point and the function are kept until the
// program exits, as is every C function's. A pointer to a function that
// native code gives (dlsym's, a GetProcAddress's, a member that it fills
// in) is the function's address, which the program calls through as
// through any (nativeFuncAt).

// callbackFrame is runtime's cNativeCallbackFrame.
type callbackFrame struct {
	ints   [6]uintptr
	floats [8]uint64
	stackp uintptr
	ctxt   uintptr
	r0, r1 uintptr
	f0, f1 uint64
	call   uintptr

	foreignFS, gslot, foreignGS uintptr
}

//go:linkname rtNewCallback runtime.c23NewCallback
func rtNewCallback() (id uint32, addr uintptr)

//go:linkname rtCallbackRegion runtime.c23CallbackRegion
func rtCallbackRegion() (base, size uintptr)

//go:linkname rtSetCallbackHandler runtime.c23SetCallbackHandler
func rtSetCallbackHandler(handler func(frame unsafe.Pointer))

//go:linkname rtNativeOwned runtime.c23NativeOwned
func rtNativeOwned(p unsafe.Pointer) bool

const (
	callbackChunk  = 1 << 10
	callbackChunks = 1 << 11 // runtime's cNativeMaxCallbacks / callbackChunk
)

var (
	callbackBase, callbackSize uintptr
	callbackLock               sync.Mutex
	// The Funcs of the entry points, by number.
	callbackFuncs [callbackChunks]atomic.Pointer[[callbackChunk]*Func]
	nativePtrs    sync.Map // native code's functions: uintptr -> *Func
)

func init() {
	callbackBase, callbackSize = rtCallbackRegion()
	rtSetCallbackHandler(callback)
}

// nativeFuncPtr returns the C pointer to fn: its entry point (memory of
// the runtime's, which only this makes a pointer to).
//
//go:nocheckptr
func nativeFuncPtr(fn *Func) *Void {
	if callbackBase == 0 {
		// Before init (a variable of the library's own that is
		// initialized to a function): as a Go object, which native
		// code cannot call.
		return nil
	}
	callbackLock.Lock()
	id, a := rtNewCallback()
	c := callbackFuncs[id/callbackChunk].Load()
	if c == nil {
		c = new([callbackChunk]*Func)
		callbackFuncs[id/callbackChunk].Store(c)
	}
	c[id%callbackChunk] = fn
	callbackLock.Unlock()
	return (*Void)(unsafe.Pointer(a))
}

// callbackFuncAt returns the Func whose entry point p is, or nil.
func callbackFuncAt(p *Void) *Func {
	d := Addr(p) - callbackBase
	if d >= callbackSize || d%32 != 0 {
		return nil
	}
	id := uint32(d / 32)
	if c := callbackFuncs[id/callbackChunk%callbackChunks].Load(); c != nil {
		return c[id%callbackChunk]
	}
	return nil
}

// nativeFuncAt returns the Func of native code's function at p, if p is
// an address of native code's. Else nil.
//
//go:nocheckptr
func nativeFuncAt(p *Void) *Func {
	a := Addr(p)
	// The functions that were called last, by their addresses: a
	// program calls a few hundred of a library's, each many times.
	slot := &nativeLast[a>>4%uintptr(len(nativeLast))]
	if fn := slot.Load(); fn != nil && fn.native == a {
		return fn
	}
	if fn, ok := nativePtrs.Load(a); ok {
		slot.Store(fn.(*Func))
		return fn.(*Func)
	}
	if a == 0 || a&(1<<54|1<<55) != 0 || !rtNativeOwned(unsafe.Pointer(a)) {
		// (A pointer that C made of an integer is not one to call.)
		return nil
	}
	fn := &Func{f: nativeFunc{a}, native: a}
	actual, _ := nativePtrs.LoadOrStore(a, fn)
	return actual.(*Func)
}

var nativeLast [1 << 12]atomic.Pointer[Func]

// callbackPlans are how the functions are called back: *Func -> *callbackPlan.
var callbackPlans sync.Map

// callback is what native code that calls an entry point calls.
func callback(frame unsafe.Pointer) {
	f := (*callbackFrame)(frame)
	id := uint32(f.ctxt)
	fn := callbackFuncs[id/callbackChunk].Load()[id%callbackChunk]
	plan, ok := callbackPlans.Load(fn)
	if !ok {
		plan, _ = callbackPlans.LoadOrStore(fn, callbackPlanOf(fn.erased()))
	}
	plan.(*callbackPlan).run(f)
}

// A callbackPlan is how a function of the program's is called back.
type callbackPlan struct {
	fn     reflect.Value
	params []reflect.Type
	result reflect.Type // or nil
}

func callbackPlanOf(f any) *callbackPlan {
	if nf, ok := f.(nativeFunc); ok {
		panic(fmt.Sprintf("c23: native code calls the program's descriptor of its function at %#x", nf.addr))
	}
	v := reflect.ValueOf(f)
	t := v.Type()
	if t.IsVariadic() {
		panic(fmt.Sprintf("c23: native code calls a variadic function (%v)", t))
	}
	p := &callbackPlan{fn: v}
	for i := 0; i < t.NumIn(); i++ {
		p.params = append(p.params, t.In(i))
	}
	if t.NumOut() > 1 {
		panic(fmt.Sprintf("c23: native code calls a function of type %v", t))
	}
	if t.NumOut() == 1 {
		p.result = t.Out(0)
	}
	return p
}

// run calls the function with the arguments of f, and puts its result
// in f.
//
//go:nocheckptr
func (p *callbackPlan) run(f *callbackFrame) {
	ni, nf, ns := 0, 0, 0
	stack := func() uintptr {
		v := *(*uintptr)(unsafe.Pointer(f.stackp + uintptr(ns)*8))
		ns++
		return v
	}
	getInt := func() uintptr {
		if ni < len(f.ints) {
			ni++
			return f.ints[ni-1]
		}
		return stack()
	}
	getFloat := func() uint64 {
		if nf < len(f.floats) {
			nf++
			return f.floats[nf-1]
		}
		return uint64(stack())
	}
	args := make([]reflect.Value, len(p.params))
	for i, t := range p.params {
		v := reflect.New(t).Elem()
		switch t.Kind() {
		case reflect.Int8:
			v.SetInt(int64(int8(getInt())))
		case reflect.Int16:
			v.SetInt(int64(int16(getInt())))
		case reflect.Int32:
			v.SetInt(int64(int32(getInt())))
		case reflect.Int, reflect.Int64:
			v.SetInt(int64(getInt()))
		case reflect.Uint8:
			v.SetUint(uint64(uint8(getInt())))
		case reflect.Uint16:
			v.SetUint(uint64(uint16(getInt())))
		case reflect.Uint32:
			v.SetUint(uint64(uint32(getInt())))
		case reflect.Uint, reflect.Uint64, reflect.Uintptr:
			v.SetUint(uint64(getInt()))
		case reflect.Bool:
			v.SetBool(getInt()&0xff != 0)
		case reflect.Float32:
			v.SetFloat(float64(math.Float32frombits(uint32(getFloat()))))
		case reflect.Float64:
			v.SetFloat(math.Float64frombits(getFloat()))
		case reflect.Pointer, reflect.UnsafePointer:
			*(*uintptr)(v.Addr().UnsafePointer()) = getInt()
		default:
			panic(fmt.Sprintf("c23: native code calls back with a %v (%v)", t, p.fn.Type()))
		}
		args[i] = v
	}
	out := p.fn.Call(args)
	if p.result == nil {
		return
	}
	r := out[0]
	switch r.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		f.r0 = uintptr(r.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		f.r0 = uintptr(r.Uint())
	case reflect.Bool:
		if r.Bool() {
			f.r0 = 1
		}
	case reflect.Float32:
		f.f0 = uint64(math.Float32bits(float32(r.Float())))
	case reflect.Float64:
		f.f0 = math.Float64bits(r.Float())
	case reflect.Pointer, reflect.UnsafePointer:
		f.r0 = addrOf(r.UnsafePointer())
	default:
		panic(fmt.Sprintf("c23: a function given to native code returns a %v (%v)", p.result, p.fn.Type()))
	}
}

// Unions in what native code is given: a union of C's whose members
// have pointers is its bytes and a UnionRef to its value, which C uses
// (UnionBox). Native code knows the bytes only: before a call that is
// given a pointer to memory with unions in it, their values are put in
// their bytes (runtime.c23UnionToBytes), and after it, their values are
// their bytes as native code left them (runtime.c23UnionFromBytes):
// XNextEvent fills an XEvent, XSendEvent sends one that C filled.

// A unionSite is a union in a type: its bytes and its UnionRef, at
// offsets.
type unionSite struct {
	bytes, n, ref uintptr
}

// A unionArg is the object that a pointer that native code is given
// points into, and the unions in it: the pointer's type is no help (a
// call through a C function pointer has *Void for every pointer), the
// object's is (runtime.c23ObjectType).
type unionArg struct {
	p     unsafe.Pointer
	sites []unionSite
}

//go:nocheckptr
func (u unionArg) toBytes() {
	for _, s := range u.sites {
		rtUnionToBytes((*unsafe.Pointer)(unsafe.Add(u.p, s.ref)), unsafe.Add(u.p, s.bytes), s.n)
	}
}

//go:nocheckptr
func (u unionArg) fromBytes() {
	for _, s := range u.sites {
		rtUnionFromBytes((*unsafe.Pointer)(unsafe.Add(u.p, s.ref)), unsafe.Add(u.p, s.bytes), s.n)
	}
}

//go:linkname rtObjectType runtime.c23ObjectType
func rtObjectType(p unsafe.Pointer) (*abi.Type, uintptr)

// unionsAt returns the unions of the object that p points into, if it
// has any.
//
//go:nocheckptr
func unionsAt(p unsafe.Pointer) (unionArg, bool) {
	t, base := rtObjectType(p)
	if t == nil {
		return unionArg{}, false
	}
	var sites []unionSite
	if v, ok := unionSitesByType.Load(t); ok {
		sites = v.([]unionSite)
	} else {
		var e any
		(*abi.EmptyInterface)(unsafe.Pointer(&e)).Type = t
		sites = unionSitesOf(reflect.TypeOf(e))
		unionSitesByType.Store(t, sites)
	}
	if len(sites) == 0 {
		return unionArg{}, false
	}
	return unionArg{unsafe.Pointer(base), sites}, true
}

var unionSitesByType sync.Map // *abi.Type -> []unionSite

//go:linkname rtUnionToBytes runtime.c23UnionToBytes
func rtUnionToBytes(slot *unsafe.Pointer, b unsafe.Pointer, n uintptr)

//go:linkname rtUnionFromBytes runtime.c23UnionFromBytes
func rtUnionFromBytes(slot *unsafe.Pointer, b unsafe.Pointer, n uintptr)

var (
	unionRefType = reflect.TypeFor[UnionRef]()
	unionSites   sync.Map // reflect.Type -> []unionSite
)

// unionSitesOf returns the unions in t: t itself, if it is a union's
// mirror (b, its bytes, and p, its UnionRef), and those in its fields
// and in the elements of its arrays (up to a few).
func unionSitesOf(t reflect.Type) []unionSite {
	if v, ok := unionSites.Load(t); ok {
		return v.([]unionSite)
	}
	var sites []unionSite
	var walk func(t reflect.Type, off uintptr, depth int)
	walk = func(t reflect.Type, off uintptr, depth int) {
		if depth > 4 || len(sites) > 64 {
			return
		}
		switch t.Kind() {
		case reflect.Struct:
			if b, ok := t.FieldByName("b"); ok {
				if p, ok := t.FieldByName("p"); ok && p.Type == unionRefType && b.Type.Kind() == reflect.Array && b.Type.Elem().Kind() == reflect.Uint8 {
					sites = append(sites, unionSite{off + b.Offset, uintptr(b.Type.Len()), off + p.Offset})
					return
				}
			}
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				walk(f.Type, off+f.Offset, depth+1)
			}
		case reflect.Array:
			for i := 0; i < t.Len() && i < 16; i++ {
				walk(t.Elem(), off+uintptr(i)*t.Elem().Size(), depth+1)
			}
		}
	}
	walk(t, 0, 0)
	unionSites.Store(t, sites)
	return sites
}
