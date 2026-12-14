// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build godot

package syscall

import (
	"sync"
	"unsafe"
)

// The files and the network of a program of the engine's are the engine's
// own: its FileAccess and DirAccess (which have the project's files, res://
// and user://, besides the system's), its StreamPeerTCP, TCPServer and
// PacketPeerUDP, and its IP for names. They are called through the
// engine's interface for an extension (graphics.gd's gd.h, whose functions
// the program calls by their names), by the names of their methods, with
// variants: nothing here is of one version of the engine.
//
// An object of the engine's is not to be used by two threads at once: each
// of a program's files and sockets has a lock for its object's calls, and
// the calls that are of no object of the program's (a class's static
// methods, a singleton's) have one lock between them (engineStatic).
// Nothing waits with one held.

// A variant is the engine's value of any type (gd_variant).
type variant [3]uint64

// callError is gd_call_error: code is zero for a call that was made.
type callError struct {
	code     uint32
	argument int32
	expected int32
}

// The types of a variant (gd.h's GD_TYPE_*).
const (
	gdBool            = 1
	gdInt             = 2
	gdString          = 4
	gdStringName      = 21
	gdObject          = 24
	gdArray           = 28
	gdPackedByteArray = 29
)

const gdUTF8 = 1

//gd:unsafe gd_string_intern
//go:noescape
func gd_string_intern(encoding uint32, text unsafe.Pointer, size int) uintptr

//gd:unsafe gd_string_decode
//go:noescape
func gd_string_decode(encoding uint32, text unsafe.Pointer, size int) uintptr

//gd:unsafe gd_string_encode
//go:noescape
func gd_string_encode(encoding uint32, s uintptr, buf unsafe.Pointer, size int) int64

//gd:unsafe gd_builtin_free
//go:noescape
func gd_builtin_free(vtype uint32, value unsafe.Pointer)

//gd:unsafe gd_variant_from
//go:noescape
func gd_variant_from(vtype uint32, value unsafe.Pointer, result *variant)

//gd:unsafe gd_variant_into
//go:noescape
func gd_variant_into(vtype uint32, v0, v1, v2 uint64, result unsafe.Pointer)

//gd:unsafe gd_variant_type
func gd_variant_type(v0, v1, v2 uint64) uint32

//gd:unsafe gd_variant_free
func gd_variant_free(v0, v1, v2 uint64)

//gd:unsafe gd_variant_data
func gd_variant_data(vtype uint32, v0, v1, v2 uint64) uintptr

//gd:unsafe gd_variant_call
//go:noescape
func gd_variant_call(v0, v1, v2 uint64, method uintptr, count int64, args, result *variant, err *callError)

//gd:unsafe gd_variant_get_indexed
//go:noescape
func gd_variant_get_indexed(v0, v1, v2 uint64, index int64, result *variant, outOfBounds *bool) bool

//gd:unsafe gd_type_construct
//go:noescape
func gd_type_construct(vtype uint32, count int64, args, result *variant, err *callError)

//gd:unsafe gd_packed_array_data
func gd_packed_array_data(vtype uint32, array0, array1 uintptr, index int64) uintptr

//gd:unsafe gd_packed_array_edit
//go:noescape
func gd_packed_array_edit(vtype uint32, array *[2]uintptr, index int64) uintptr

//gd:unsafe gd_object_singleton
func gd_object_singleton(name uintptr) uintptr

//gd:unsafe gd_file_access_read
//go:noescape
func gd_file_access_read(file uintptr, buf unsafe.Pointer, size int64) int64

//gd:unsafe gd_file_access_write
//go:noescape
func gd_file_access_write(file uintptr, buf unsafe.Pointer, size int64)

// engineStatic is held for a call that is of no object of the program's.
var engineStatic sync.Mutex

var (
	engineNames   map[string]uintptr // (with engineNamesMu) the engine's names, kept
	engineNamesMu sync.Mutex
	engineOnce    sync.Once
	engineClassDB variant
	engineIs      bool
)

// engineName returns the engine's name (its StringName) of s.
func engineName(s string) uintptr {
	engineNamesMu.Lock()
	defer engineNamesMu.Unlock()
	if n, ok := engineNames[s]; ok {
		return n
	}
	if engineNames == nil {
		engineNames = make(map[string]uintptr)
	}
	n := gd_string_intern(gdUTF8, unsafe.Pointer(unsafe.StringData(s)), len(s))
	engineNames[s] = n
	return n
}

// engine reports whether there is an engine with the classes below (a
// program that is run without one, as a test of the compiler's is, has
// neither files nor a network).
func engine() bool {
	engineOnce.Do(func() {
		db := gd_object_singleton(engineName("ClassDB"))
		if db == 0 {
			return
		}
		gd_variant_from(gdObject, unsafe.Pointer(&db), &engineClassDB)
		engineIs = true
	})
	return engineIs
}

func (v variant) free() { gd_variant_free(v[0], v[1], v[2]) }

func variantInt(i int64) (v variant) {
	gd_variant_from(gdInt, unsafe.Pointer(&i), &v)
	return v
}

func variantBool(b bool) (v variant) {
	gd_variant_from(gdBool, unsafe.Pointer(&b), &v)
	return v
}

// variantString returns a variant of s, which is to be freed.
func variantString(s string) (v variant) {
	str := gd_string_decode(gdUTF8, unsafe.Pointer(unsafe.StringData(s)), len(s))
	gd_variant_from(gdString, unsafe.Pointer(&str), &v)
	gd_builtin_free(gdString, unsafe.Pointer(&str))
	return v
}

func variantName(s string) (v variant) {
	name := engineName(s)
	gd_variant_from(gdStringName, unsafe.Pointer(&name), &v)
	return v
}

// variantBytes returns a variant of a PackedByteArray of b, which is to
// be freed.
func variantBytes(b []byte) (v variant) {
	var err callError
	gd_type_construct(gdPackedByteArray, 0, nil, &v, &err)
	if len(b) == 0 {
		return v
	}
	v.call("resize", variantInt(int64(len(b)))).free()
	array := (*[2]uintptr)(unsafe.Pointer(gd_variant_data(gdPackedByteArray, v[0], v[1], v[2])))
	if p := gd_packed_array_edit(gdPackedByteArray, array, 0); p != 0 {
		copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), len(b)), b)
	}
	return v
}

func (v variant) int() (i int64) {
	if gd_variant_type(v[0], v[1], v[2]) != gdInt {
		return 0
	}
	gd_variant_into(gdInt, v[0], v[1], v[2], unsafe.Pointer(&i))
	return i
}

func (v variant) bool() (b bool) {
	if gd_variant_type(v[0], v[1], v[2]) != gdBool {
		return false
	}
	gd_variant_into(gdBool, v[0], v[1], v[2], unsafe.Pointer(&b))
	return b
}

func (v variant) string() string {
	if gd_variant_type(v[0], v[1], v[2]) != gdString {
		return ""
	}
	var str uintptr
	gd_variant_into(gdString, v[0], v[1], v[2], unsafe.Pointer(&str))
	defer gd_builtin_free(gdString, unsafe.Pointer(&str))
	n := gd_string_encode(gdUTF8, str, nil, 0)
	if n <= 0 {
		return ""
	}
	buf := make([]byte, n)
	gd_string_encode(gdUTF8, str, unsafe.Pointer(&buf[0]), len(buf))
	return string(buf)
}

// object returns the address of the variant's object, zero if it has none.
func (v variant) object() (o uintptr) {
	if gd_variant_type(v[0], v[1], v[2]) != gdObject {
		return 0
	}
	gd_variant_into(gdObject, v[0], v[1], v[2], unsafe.Pointer(&o))
	return o
}

// index returns the variant's element i, which is to be freed.
func (v variant) index(i int) (e variant) {
	var out bool
	gd_variant_get_indexed(v[0], v[1], v[2], int64(i), &e, &out)
	return e
}

// bytes copies the variant's PackedByteArray to b and returns how many
// bytes it had (which may be more than b holds).
func (v variant) bytes(b []byte) int {
	if gd_variant_type(v[0], v[1], v[2]) != gdPackedByteArray {
		return 0
	}
	n := int(v.call("size").int())
	if n == 0 || len(b) == 0 {
		return n
	}
	array := (*[2]uintptr)(unsafe.Pointer(gd_variant_data(gdPackedByteArray, v[0], v[1], v[2])))
	if p := gd_packed_array_data(gdPackedByteArray, array[0], array[1], 0); p != 0 {
		copy(b, unsafe.Slice((*byte)(unsafe.Pointer(p)), n))
	}
	return n
}

// strings returns the strings of the variant's array (of any kind).
func (v variant) strings() []string {
	n := int(v.call("size").int())
	list := make([]string, 0, n)
	for i := 0; i < n; i++ {
		e := v.index(i)
		list = append(list, e.string())
		e.free()
	}
	return list
}

// call calls the method of the variant's value with the arguments, which
// it frees: the result is to be freed, and is nil if there was no such
// call to make.
func (v variant) call(method string, args ...variant) (result variant) {
	var err callError
	var first *variant
	if len(args) > 0 {
		first = &args[0]
	}
	gd_variant_call(v[0], v[1], v[2], engineName(method), int64(len(args)), first, &result, &err)
	for _, arg := range args {
		arg.free()
	}
	if err.code != 0 {
		result.free()
		return variant{}
	}
	return result
}

// static calls a static method of a class of the engine's, as call does.
// engineStatic is held.
func static(class, method string, args ...variant) variant {
	all := make([]variant, 0, 2+len(args))
	all = append(all, variantName(class), variantName(method))
	all = append(all, args...)
	return engineClassDB.call("class_call_static", all...)
}

// instantiate returns a new object of the class, a variant that is nil if
// there is none and is to be freed, which frees an object that counts its
// references. engineStatic is held.
func instantiate(class string) variant {
	return engineClassDB.call("instantiate", variantName(class))
}

// singleton returns a singleton of the engine's, which is not to be freed.
func singleton(name string) (v variant) {
	o := gd_object_singleton(engineName(name))
	gd_variant_from(gdObject, unsafe.Pointer(&o), &v)
	return v
}

// The engine's errors (its Error) that are told apart.
const (
	gdOK                 = 0
	gdErrFileNotFound    = 7
	gdErrFileBadPath     = 9
	gdErrFileNoPerm      = 10
	gdErrFileAlreadyUse  = 11
	gdErrFileCantOpen    = 12
	gdErrFileEOF         = 18
	gdErrAlreadyInUse    = 22
	gdErrCantConnect     = 25
	gdErrCantResolve     = 26
	gdErrInvalidParam    = 31
	gdErrAlreadyExists   = 32
	gdErrDoesNotExist    = 33
	gdErrBusy            = 44
	gdErrUnavailable     = 2
	gdErrUnauthorized    = 4
	gdErrConnectionError = 27
)

// engineErrno is the error of the engine's as one of a system's.
func engineErrno(code int64) error {
	switch code {
	case gdOK:
		return nil
	case gdErrFileNotFound, gdErrDoesNotExist, gdErrFileBadPath:
		return ENOENT
	case gdErrFileNoPerm, gdErrUnauthorized:
		return EACCES
	case gdErrFileAlreadyUse, gdErrBusy:
		return EBUSY
	case gdErrAlreadyExists:
		return EEXIST
	case gdErrAlreadyInUse:
		return EADDRINUSE
	case gdErrCantConnect, gdErrConnectionError:
		return ECONNREFUSED
	case gdErrCantResolve:
		return EHOSTUNREACH
	case gdErrInvalidParam:
		return EINVAL
	case gdErrUnavailable:
		return ENOTSUP
	}
	return EIO
}
