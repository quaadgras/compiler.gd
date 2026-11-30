// run

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test that what the compiler says of types and of interfaces, for
// the calls that it evaluates, is what package reflect and the
// program say when they run: every function is called with constants,
// which the compiler may evaluate, and through a function value,
// which it does not.

package main

import (
	"fmt"
	"os"
	"reflect"
)

var failed bool

func check[T comparable](name string, got, want T) {
	if got != want {
		fmt.Printf("%s: compiled %v, run %v\n", name, got, want)
		failed = true
	}
}

//go:noinline
func run[F any](f F) F { return f }

type T struct {
	A int `json:"a,omitempty" db:"col_a"`
	B string
	c [3]uint16
	P *T
	E
	F float32 `json:"-"`
	S []byte
	M map[string]int
	I fmt.Stringer
	G func(int, ...string) (bool, error)
}

type E struct{ X, Y int8 }

type Named int

func (n Named) String() string { return "named" }
func (n Named) ordinal() int   { return int(n) * 2 }

type shape interface{ area() int }
type sq struct{ s int }
type rect struct{ w, h int }

func (s sq) area() int    { return s.s * s.s }
func (r *rect) area() int { return r.w * r.h }

func kind(x any) string     { return reflect.TypeOf(x).Kind().String() }
func tag(key string) string { return reflect.TypeOf(T{}).Field(0).Tag.Get(key) }
func lookup(key string) bool {
	_, ok := reflect.TypeOf(T{}).Field(5).Tag.Lookup(key)
	return ok
}
func fields() int          { return reflect.TypeOf(T{}).NumField() }
func deep(a, b any) bool   { return reflect.DeepEqual(a, b) }
func viaValue(x any) int64 { return reflect.ValueOf(x).Int() + 1 }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

func describeType(t reflect.Type) string {
	s := t.String() + ":" + t.Name() + ":" + t.PkgPath() + ":" + t.Kind().String() + ":" +
		itoa(int(t.Size())) + ":" + itoa(t.Align()) + ":" + itoa(t.FieldAlign())
	if t.Comparable() {
		s += ":comparable"
	}
	switch t.Kind() {
	case reflect.Struct:
		s += "{"
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			s += f.Name + " " + f.PkgPath + " " + string(f.Tag) + " " + itoa(int(f.Offset)) + " " + itoa(f.Index[0]) + " "
			if f.Anonymous {
				s += "embedded "
			}
			if f.IsExported() {
				s += "exported "
			}
			if f.Type != t {
				s += describeType(f.Type)
			}
			s += ";"
		}
		s += "}"
	case reflect.Pointer, reflect.Slice:
		if t.Elem().Kind() != reflect.Struct {
			s += " of " + describeType(t.Elem())
		}
	case reflect.Array:
		s += " of " + itoa(t.Len()) + " " + describeType(t.Elem())
	case reflect.Map:
		s += " of " + describeType(t.Key()) + " to " + describeType(t.Elem())
	case reflect.Func:
		s += "("
		for i := 0; i < t.NumIn(); i++ {
			s += describeType(t.In(i)) + ","
		}
		s += ")("
		for i := 0; i < t.NumOut(); i++ {
			s += describeType(t.Out(i)) + ","
		}
		s += ")"
		if t.IsVariadic() {
			s += "variadic"
		}
	case reflect.Int, reflect.Int8, reflect.Uint16, reflect.Float32:
		s += " " + itoa(t.Bits()) + " bits"
	}
	return s
}
func describe(x any) string { return describeType(reflect.TypeOf(x)) }

func sumFields(x any) int64 {
	v := reflect.ValueOf(x)
	var s int64
	for i := 0; i < v.NumField(); i++ {
		switch f := v.Field(i); f.Kind() {
		case reflect.Int:
			s += f.Int()
		case reflect.String:
			s += int64(f.Len()) + int64(len(f.String()))
		case reflect.Array:
			for j := 0; j < f.Len(); j++ {
				s += int64(f.Index(j).Uint())
			}
		case reflect.Pointer:
			if !f.IsNil() {
				s += 1000 + int64(f.Elem().Field(0).Int())
			}
		case reflect.Struct:
			s += sumFields(f.Interface())
		case reflect.Int8:
			s += f.Int() * 100
		case reflect.Float32:
			s += int64(f.Float() * 4)
		case reflect.Slice:
			if f.IsNil() {
				s += 50000
			}
			s += int64(f.Len()) * 10000
		}
	}
	if v.Type() == reflect.TypeOf(T{}) && v.Type() != reflect.TypeOf(E{}) {
		s += 1000000
	}
	return s
}

func area(s shape) int { return s.area() }
func classify(x any) string {
	switch x := x.(type) {
	case nil:
		return "nil"
	case int:
		return "int " + itoa(x)
	case string, []byte:
		return "string or bytes"
	case fmt.Stringer:
		return "stringer " + x.String()
	case shape:
		return "shape " + itoa(x.area())
	case error:
		return "error " + x.Error()
	}
	return "other"
}
func assert(x any) int {
	if n, ok := x.(int); ok {
		return n
	}
	if s, ok := x.(fmt.Stringer); ok {
		return len(s.String()) + x.(Named).ordinal()
	}
	return -1
}
func ifaceEq(x, y any) bool { return x == y && y != nil }

type myErr struct{ code int }

func (e *myErr) Error() string { return "code " + itoa(e.code) }

func parse(s string) (int, error) {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, &myErr{i}
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, nil
}
func parsed(s string) string {
	n, err := parse(s)
	if err != nil {
		return err.Error()
	}
	return itoa(n * 2)
}

func returnsPointer(n int, more ...string) *int { n += len(more); return &n }

func main() {
	var x T
	var p *T

	check("kind int", kind(1), run(kind)(1))
	check("kind string", kind("s"), run(kind)("s"))
	check("kind struct", kind(T{}), run(kind)(T{}))
	check("kind slice", kind([]int(nil)), run(kind)([]int(nil)))
	check("kind named", kind(Named(1)), run(kind)(Named(1)))
	check("tag", tag("json"), run(tag)("json"))
	check("tag db", tag("db"), run(tag)("db"))
	check("tag none", tag("xml"), run(tag)("xml"))
	check("lookup", lookup("json"), run(lookup)("json"))
	check("lookup none", lookup("xml"), run(lookup)("xml"))
	check("fields", fields(), run(fields)())
	check("deep", deep(1, 1), run(deep)(1, 1))
	check("deep types", deep(1, int8(1)), run(deep)(1, int8(1)))
	check("deep struct", deep(E{1, 2}, E{1, 3}), run(deep)(E{1, 2}, E{1, 3}))
	check("deep slice", deep([]int{1}, []int{1}), run(deep)([]int{1}, []int{1}))
	check("deep nil slice", deep([]int{}, []int(nil)), run(deep)([]int{}, []int(nil)))
	check("viaValue", viaValue(41), run(viaValue)(41))

	check("describe T", describe(T{}), run(describe)(T{}))
	check("describe E", describe(E{}), run(describe)(E{}))
	check("describe int", describe(1), run(describe)(1))
	check("describe Named", describe(Named(1)), run(describe)(Named(1)))
	check("describe array", describe([3]uint16{}), run(describe)([3]uint16{}))
	check("describe slice", describe([]float32(nil)), run(describe)([]float32(nil)))
	check("describe anon", describe(struct {
		A int `k:"v"`
		b bool
	}{}), run(describe)(struct {
		A int `k:"v"`
		b bool
	}{}))
	check("sumFields", sumFields(T{A: 5, B: "abc", c: [3]uint16{1, 2, 3}, E: E{4, 5}, F: 1.5}),
		run(sumFields)(T{A: 5, B: "abc", c: [3]uint16{1, 2, 3}, E: E{4, 5}, F: 1.5}))
	check("sumFields E", sumFields(E{4, 5}), run(sumFields)(E{4, 5}))

	check("area", area(sq{3}), run(area)(sq{3}))
	check("classify nil", classify(nil), run(classify)(nil))
	check("classify int", classify(7), run(classify)(7))
	check("classify string", classify("x"), run(classify)("x"))
	check("classify Named", classify(Named(1)), run(classify)(Named(1)))
	check("classify shape", classify(sq{2}), run(classify)(sq{2}))
	check("classify other", classify(1.5), run(classify)(1.5))
	check("assert int", assert(3), run(assert)(3))
	check("assert Named", assert(Named(4)), run(assert)(Named(4)))
	check("assert other", assert("s"), run(assert)("s"))
	check("ifaceEq", ifaceEq(1, 1), run(ifaceEq)(1, 1))
	check("ifaceEq types", ifaceEq(1, Named(1)), run(ifaceEq)(1, Named(1)))
	check("ifaceEq struct", ifaceEq(E{1, 2}, E{1, 2}), run(ifaceEq)(E{1, 2}, E{1, 2}))
	check("parsed", parsed("1234"), run(parsed)("1234"))
	check("parsed error", parsed("12x4"), run(parsed)("12x4"))

	// The type of a variable is known when its value is not.
	xt, pt := run(reflect.TypeOf)(x), run(reflect.TypeOf)(p)
	check("TypeOf Size", reflect.TypeOf(x).Size(), xt.Size())
	check("TypeOf Elem", reflect.TypeOf(p).Elem().Field(2).Type.Len(), pt.Elem().Field(2).Type.Len())
	check("TypeOf Field", reflect.TypeOf(x).Field(0).Name, xt.Field(0).Name)
	check("TypeOf Offset", reflect.TypeOf(x).Field(5).Offset, xt.Field(5).Offset)
	check("TypeOf Kind", reflect.TypeOf(x.c).Elem().Kind(), xt.Field(2).Type.Elem().Kind())
	check("TypeOf String", reflect.TypeOf(&x.G).String(), run(reflect.TypeOf)(&x.G).String())
	check("TypeOf map", reflect.TypeOf(x.M).String(), run(reflect.TypeOf)(x.M).String())
	check("TypeFor", reflect.TypeFor[T]().Name(), xt.Name())
	check("TypeFor iface", reflect.TypeFor[fmt.Stringer]().String(), "fmt.Stringer")
	check("TypeFor PkgPath", reflect.TypeFor[fmt.Stringer]().PkgPath(), "fmt")
	check("TypeFor error", reflect.TypeFor[error]().PkgPath()+reflect.TypeFor[error]().Name(), "error")

	// And through a variable that nothing assigns to.
	t := reflect.TypeOf(x)
	check("local Type Size", t.Size(), xt.Size())
	check("local Type Field", t.Field(3).Type.Elem().Field(1).Name, xt.Field(3).Type.Elem().Field(1).Name)
	u := reflect.TypeOf(x)
	if len(os.Args) > 5 {
		u = reflect.TypeOf(p)
	}
	check("assigned Type", u.Kind(), reflect.Struct)

	// A function that returns a pointer has the parameters that it was written with.
	ft := reflect.TypeOf(returnsPointer)
	rft := run(reflect.TypeOf)(returnsPointer)
	check("func NumIn", ft.NumIn(), rft.NumIn())
	check("func In", ft.In(1).String(), rft.In(1).String())
	check("func IsVariadic", ft.IsVariadic(), rft.IsVariadic())
	check("func NumOut", ft.NumOut(), rft.NumOut())
	check("func String", ft.String(), rft.String())

	if failed {
		os.Exit(1)
	}
}
