// run

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test that calls that the compiler evaluates have the results that
// they have when the program runs them: every function is called
// with constants, which the compiler may evaluate, and through a
// function value, which it does not.

package main

import (
	"fmt"
	"math"
	"math/bits"
	"os"
	"strings"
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

// Integers of every size wrap as the target's do.

func wrap8(x int8) int8       { return x*x + 100 }
func wrapU8(x uint8) uint8    { return x*3 - 200 }
func wrap16(x int16) int16    { return x * x * x }
func wrap32(x int32) int32    { return x*x*x + x<<20 }
func wrapU32(x uint32) uint32 { return ^x*2654435761 - 7 }
func wrap64(x int64) int64    { return x*x*x*x - x>>3 }
func wrapU64(x uint64) uint64 { return x*x*x*x ^ x>>61 }
func wrapInt(x int) int       { return x * x * x * x * x }
func wrapUintptr(x uintptr) uintptr {
	for i := 0; i < 70; i++ {
		x = x*3 + 1
	}
	return x
}

func divmod(x, y int) int        { return x/y*1000 + x%y }
func divmodU(x, y uint32) uint32 { return x/y*1000 + x%y }
func divmod8(x, y int8) int8     { return x/y + x%y }
func shifts(x int32, s uint) int32 {
	return x<<s + x>>s + int32(uint32(x)>>s)
}
func shiftSigned(x uint64, s int) uint64 { return x<<s | x>>(s+60) }
func bitops(x, y uint16) uint16          { return x&y | x&^y ^ (x | y) }
func negs(x int8) int8                   { return -x + ^x }
func convs(x int64) int64 {
	return int64(int8(x)) + int64(uint8(x)) + int64(int16(x)) + int64(uint16(x)) + int64(int32(x)) + int64(uint32(x))
}

// Floats.

// (The products are converted so that no machine fuses them with a sum:
// the compiler's evaluation does not.)
func f64(x float64) float64 { return (float64(x*x) + 1/x - 0.1) / 3 }
func f32(x float32) float32 {
	s := float32(0)
	for i := 0; i < 100; i++ {
		s += x / float32(i+1)
	}
	return s
}
func floatInt(x float64) int   { return int(x*1000) + int(int8(x)) }
func intFloat(x int64) float64 { return float64(x)/3 + float64(float32(x)) + float64(uint64(x)) }
func floatCmp(x, y float64) int {
	n := 0
	if x < y {
		n |= 1
	}
	if x <= y {
		n |= 2
	}
	if x == y {
		n |= 4
	}
	if x != y {
		n |= 8
	}
	return n
}
func newton(x float64) float64 {
	z := x / 2
	for i := 0; i < 30; i++ {
		z -= (float64(z*z) - x) / (2 * z)
	}
	return z
}
func fbits(x float64) uint64 { return math.Float64bits(x) ^ uint64(math.Float32bits(float32(x))) }
func mathAbs(x float64) float64 {
	return math.Abs(x) + math.Float64frombits(0x4000000000000000)
}
func bitsFuncs(x uint32) int {
	return bits.LeadingZeros32(x) + 100*bits.TrailingZeros32(x) + 10000*bits.OnesCount32(x) + 1000000*bits.Len32(x) +
		bits.LeadingZeros8(uint8(x)) + bits.TrailingZeros16(uint16(x)) + bits.Len(uint(x)) + bits.LeadingZeros64(uint64(x)) +
		int(bits.RotateLeft32(x, 7)&0xff) + int(bits.Reverse8(uint8(x)))
}

// Strings.

func hash(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return h
}
func runes(s string) int {
	n := 0
	for i, r := range s {
		n = n*31 + i + int(r)
	}
	return n
}
func reverse(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}
func reverseRunes(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r) + string(rune(len(r)+'0')) + string(rune(-1))
}
func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out + s[1:] + s[:1] + s[1:2]
}
func strCmp(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
func bytesArg(b []byte) int { return len(b)*1000 + int(b[0]) + cap(b[:1:2]) }

// Arrays are values, slices share.

func arrays(n int) int {
	var a [8]int
	for i := range a {
		a[i] = i * n
	}
	b := a
	b[3] = 1000
	p := &a[2]
	*p += 5
	a = b
	c := [2][2]int{{1, 2}, {3, 4}}
	d := c
	d[1][0] = 50
	sum := 0
	for _, v := range a {
		sum += v
	}
	return sum + *p + c[1][0] + d[1][0] + len(a)
}
func swapArrays(n int) int {
	a := [3]int{n, 2, 3}
	b := [3]int{4, 5, 6}
	a, b = b, a
	return a[0]*100 + b[0]
}
func rangeCopies(n int) int {
	a := [4]int{n, n, n, n}
	s := 0
	for i, v := range a {
		a[3] = 100
		s += v + i
	}
	for i, v := range &a {
		a[3] = 7
		s += v * i
	}
	return s
}
func slices(n int) int {
	s := make([]int, 0, 4)
	for i := 0; i < n; i++ {
		s = append(s, i*i)
	}
	t := s[2:5]
	t[0] = -1
	u := append(t[:1:1], 99)
	u[0] = 12345
	v := append([]int(nil), s...)
	v[1] = 77
	w := make([]int, 3)
	c := copy(w, s[1:])
	c += copy(s, s[2:])
	var z []int
	sum := c + len(t) + cap(t) + len(z)
	if z == nil {
		sum += 1000
	}
	if s[:0] != nil {
		sum += 2000
	}
	for _, x := range s {
		sum += x
	}
	for _, x := range w {
		sum += x
	}
	return sum + t[0] + v[1] + u[1]
}
func appendAliases(n int) int {
	a := make([]int, 2, 10)
	b := append(a, n)
	c := append(a, n+1)
	return b[2]*10 + c[2] + len(a)
}
func appendString(s string) string {
	b := []byte("x")
	b = append(b, s...)
	b = append(b, '!', '?')
	clear(b[:1])
	return string(b)
}
func sieve(n int) int {
	composite := make([]bool, n+1)
	count := 0
	for i := 2; i <= n; i++ {
		if composite[i] {
			continue
		}
		count++
		for j := i * i; j <= n; j += i {
			composite[j] = true
		}
	}
	return count
}
func crcTable(poly uint32, i int) uint32 {
	var t [256]uint32
	for i := range t {
		crc := uint32(i)
		for j := 0; j < 8; j++ {
			if crc&1 == 1 {
				crc = crc>>1 ^ poly
			} else {
				crc >>= 1
			}
		}
		t[i] = crc
	}
	return t[i]
}

// Structs and pointers.

type point struct {
	x, y int
	tag  string
	in   [2]int8
}

func (p point) sum() int          { return p.x + p.y + len(p.tag) + int(p.in[1]) }
func (p *point) scale(n int)      { p.x *= n; p.y *= n; p.in[1]++ }
func (p point) moved(d int) point { p.x += d; return p }

type celsius float64

func (c celsius) fahrenheit() float64 { return float64(float64(c)*9/5) + 32 }

func structs(n int) int {
	p := point{x: n, y: 2, tag: "pt"}
	q := p
	q.scale(10)
	r := &q
	r.y++
	s := r.moved(5)
	pp := &point{y: 7}
	pp.scale(n)
	np := new(point)
	np.in[0] = 3
	same := 0
	if r == &q {
		same = 1
	}
	if r != pp && pp != nil {
		same += 2
	}
	if p == (point{x: n, y: 2, tag: "pt"}) {
		same += 4
	}
	return p.sum()*1000000 + q.sum()*10000 + s.sum()*100 + pp.sum() + np.sum() + same
}

type node struct {
	val  int
	next *node
}

func list(n int) int {
	var head *node
	for i := 0; i < n; i++ {
		head = &node{i, head}
	}
	s := 0
	for p := head; p != nil; p = p.next {
		s = s*3 + p.val
	}
	return s
}
func loopVars(n int) int {
	var ps []*int
	for i := 0; i < n; i++ {
		ps = append(ps, &i)
	}
	for _, v := range []int{10, 20} {
		ps = append(ps, &v)
	}
	s := 0
	for _, p := range ps {
		s = s*7 + *p
	}
	return s
}
func swap(a, b *int) { *a, *b = *b, *a }
func pointers(n int) int {
	x, y := n, 2
	swap(&x, &y)
	p := &x
	pp := &p
	**pp += 40
	return x*100 + y
}

// Control flow.

func fib(n int) int {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}
func even(n int) bool {
	if n == 0 {
		return true
	}
	return odd(n - 1)
}
func odd(n int) bool {
	if n == 0 {
		return false
	}
	return even(n - 1)
}
func labels(n int) int {
	s := 0
outer:
	for i := 0; i < n; i++ {
		for j := 0; ; j++ {
			switch {
			case j > i:
				continue outer
			case i*j > 50:
				break outer
			case j == 3:
				break
			default:
				s++
			}
			s += j
		}
	}
	return s
}
func switches(n int) int {
	s := 0
	for i := 0; i < n; i++ {
		switch x := i % 7; x {
		case 0, 1:
			s += 1
			fallthrough
		case 2:
			s += 10
		case 3:
			if i > 10 {
				break
			}
			s += 100
		default:
			s += 1000
		}
	}
	switch "b" + itoa(n) {
	case "b20":
		s *= 2
	}
	return s
}
func divMod(x, y int) (q, r int) {
	q = x / y
	r = x - q*y
	return
}
func multi(x int) int {
	q, r := divMod(x, 7)
	a, b := pair(q)
	return q*1000 + r*100 + a + b
}
func pair(x int) (int, int) { return x + 1, x * 2 }
func named(x int) (r int) {
	for r = x; r > 10; r /= 2 {
	}
	return r + 1
}
func variadic(xs ...int) int {
	s := len(xs)
	for _, x := range xs {
		s = s*10 + x
	}
	return s
}
func minmax(a, b, c int) int { return min(a, b, c)*100 + max(a, b) + len(min("b", "a")) }
func rangeInt(n uint8) int {
	s := 0
	for i := range n {
		s += int(i)
	}
	return s
}
func collatz(n uint64) int {
	steps := 0
	for n != 1 {
		if n%2 == 0 {
			n /= 2
		} else {
			n = 3*n + 1
		}
		steps++
	}
	return steps
}

// What the compiler must leave for the program to do.

var counter int
var table = [4]int{1, 2, 3, 4}

func effect(n int) int       { counter += n; return counter }
func readsGlobal(i int) int  { return table[i] * 2 }
func deferred(n int) (r int) { defer func() { r *= 2 }(); return n + 1 }
func closure(n int) int      { f := func(x int) int { return x + n }; return f(1) }
func viaIface(n int) int     { var s any = n; return s.(int) }
func maps(n int) int         { m := map[int]int{1: n}; return m[1] }
func divides(x, y int) int   { return x / y }
func indexes(i int) int      { var a [4]int; s := a[:]; return s[i] }
func forever(n int) int {
	for n != 0 {
		n |= 1
	}
	return n
}
func deep(n int) int {
	if n == 0 {
		return 0
	}
	return deep(n-1) + 1
}
func infNaN(x float64) float64  { return (x - x) / (x - x) }
func negZero(x float64) float64 { return -x * 0 }

//go:noinline
func notInlined(n int) int { counter++; return n }

func panics(f func()) (msg string) {
	defer func() { msg = fmt.Sprint(recover()) }()
	f()
	return "no panic"
}

func squares(n int) (t [16]uint32) {
	for i := range t {
		t[i] = uint32(i * i * n)
	}
	return
}

type padded struct {
	a int8
	_ [3]byte
	f float32
	s [2]string
}

func mkPoint(n int) point   { return point{x: n, y: -n, tag: itoa(n), in: [2]int8{1, int8(n)}} }
func mkPadded(n int) padded { return padded{a: int8(n), f: 1.5, s: [2]string{"a", itoa(n)}} }
func big(n int) (t [10000]int) {
	for i := range t {
		t[i] = i + n
	}
	return
}

var crcTab = makeTable(0xedb88320)

func makeTable(poly uint32) (t [256]uint32) {
	for i := range t {
		crc := uint32(i)
		for j := 0; j < 8; j++ {
			if crc&1 == 1 {
				crc = crc>>1 ^ poly
			} else {
				crc >>= 1
			}
		}
		t[i] = crc
	}
	return
}

func crcOf(s string) uint32 {
	crc := ^uint32(0)
	for i := 0; i < len(s); i++ {
		crc = crcTab[byte(crc)^s[i]] ^ crc>>8
	}
	return ^crc
}

var globalSquares = squares(4)
var global = hash("global")
var globalStr = reverse("stressed")

func main() {
	check("wrap8", wrap8(111), run(wrap8)(111))
	check("wrapU8", wrapU8(99), run(wrapU8)(99))
	check("wrap16", wrap16(1234), run(wrap16)(1234))
	check("wrap32", wrap32(123456), run(wrap32)(123456))
	check("wrapU32", wrapU32(123456), run(wrapU32)(123456))
	check("wrap64", wrap64(-1234567891), run(wrap64)(-1234567891))
	check("wrapU64", wrapU64(12345678912), run(wrapU64)(12345678912))
	check("wrapInt", wrapInt(123456), run(wrapInt)(123456))
	check("wrapUintptr", wrapUintptr(7), run(wrapUintptr)(7))
	check("divmod", divmod(-17, 5), run(divmod)(-17, 5))
	check("divmod2", divmod(17, -5), run(divmod)(17, -5))
	check("divmod3", divmod(math.MinInt, -1), run(divmod)(math.MinInt, -1))
	check("divmodU", divmodU(4000000000, 7), run(divmodU)(4000000000, 7))
	check("divmod8", divmod8(-128, -1), run(divmod8)(-128, -1))
	check("shifts", shifts(-123456789, 5), run(shifts)(-123456789, 5))
	check("shifts2", shifts(-123456789, 40), run(shifts)(-123456789, 40))
	check("shifts3", shifts(123456789, 31), run(shifts)(123456789, 31))
	check("shiftSigned", shiftSigned(0xdeadbeefcafe, 3), run(shiftSigned)(0xdeadbeefcafe, 3))
	check("shiftSigned2", shiftSigned(0xdeadbeefcafe, 64), run(shiftSigned)(0xdeadbeefcafe, 64))
	check("bitops", bitops(0xf0f0, 0x3c3c), run(bitops)(0xf0f0, 0x3c3c))
	check("negs", negs(-128), run(negs)(-128))
	check("convs", convs(0x123456789abcdef), run(convs)(0x123456789abcdef))
	check("convs2", convs(-2), run(convs)(-2))

	check("f64", f64(1.7), run(f64)(1.7))
	check("f32", f32(1.7), run(f32)(1.7))
	check("floatInt", floatInt(-3.99), run(floatInt)(-3.99))
	check("intFloat", intFloat(-1234567890123456789), run(intFloat)(-1234567890123456789))
	check("intFloat2", intFloat(16777217), run(intFloat)(16777217))
	check("floatCmp", floatCmp(1, 2), run(floatCmp)(1, 2))
	check("floatCmp2", floatCmp(2, 2), run(floatCmp)(2, 2))
	check("newton", newton(2), run(newton)(2))
	check("fbits", fbits(-1.1), run(fbits)(-1.1))
	check("mathAbs", mathAbs(-2.5), run(mathAbs)(-2.5))
	check("bitsFuncs", bitsFuncs(0x00f0a500), run(bitsFuncs)(0x00f0a500))
	check("bitsFuncs0", bitsFuncs(0), run(bitsFuncs)(0))
	check("sqrt", math.Sqrt(2), run(math.Sqrt)(2))
	check("floor", math.Floor(-2.5), run(math.Floor)(-2.5))
	check("celsius", celsius(100).fahrenheit(), run(celsius.fahrenheit)(100))

	check("hash", hash("hello, world"), run(hash)("hello, world"))
	check("hashEmpty", hash(""), run(hash)(""))
	check("runes", runes("héllo, 世界\xff!"), run(runes)("héllo, 世界\xff!"))
	check("reverse", reverse("stressed"), run(reverse)("stressed"))
	check("reverseRunes", reverseRunes("héllo, 世界"), run(reverseRunes)("héllo, 世界"))
	check("repeat", repeat("ab", 5), run(repeat)("ab", 5))
	check("strCmp", strCmp("abc", "abd")+strCmp("b", "a")*10+strCmp("", "")*100, run(strCmp)("abc", "abd")+run(strCmp)("b", "a")*10)
	check("itoa", itoa(-987654321), run(itoa)(-987654321))
	check("bytesArg", bytesArg([]byte("xyz")), run(bytesArg)([]byte("xyz")))
	check("strings.Repeat", strings.Repeat("ab", 3), run(strings.Repeat)("ab", 3))
	check("strings.ToUpper", strings.ToUpper("héllo"), run(strings.ToUpper)("héllo"))
	check("strings.Index", strings.Index("chicken", "ken"), run(strings.Index)("chicken", "ken"))

	check("arrays", arrays(3), run(arrays)(3))
	check("swapArrays", swapArrays(1), run(swapArrays)(1))
	check("rangeCopies", rangeCopies(5), run(rangeCopies)(5))
	check("slices", slices(9), run(slices)(9))
	check("appendAliases", appendAliases(5), run(appendAliases)(5))
	check("appendString", appendString("abc"), run(appendString)("abc"))
	check("sieve", sieve(1000), run(sieve)(1000))
	check("crcTable", crcTable(0xedb88320, 200), run(crcTable)(0xedb88320, 200))

	check("structs", structs(3), run(structs)(3))
	check("method", point{x: 1, y: 2, tag: "abc"}.sum(), run(point.sum)(point{x: 1, y: 2, tag: "abc"}))
	check("list", list(10), run(list)(10))
	check("loopVars", loopVars(4), run(loopVars)(4))
	check("pointers", pointers(1), run(pointers)(1))

	check("fib", fib(20), run(fib)(20))
	check("even", even(101), run(even)(101))
	check("labels", labels(20), run(labels)(20))
	check("switches", switches(20), run(switches)(20))
	check("multi", multi(100), run(multi)(100))
	check("named", named(1000), run(named)(1000))
	check("variadic", variadic(1, 2, 3), run(variadic)(1, 2, 3))
	check("variadic0", variadic(), run(variadic)())
	check("minmax", minmax(3, -1, 2), run(minmax)(3, -1, 2))
	check("rangeInt", rangeInt(200), run(rangeInt)(200))
	check("collatz", collatz(27), run(collatz)(27))
	check("nested", fib(len(itoa(hashInt("abc")))), run(fib)(len(run(itoa)(run(hashInt)("abc")))))

	check("global", global, run(hash)("global"))
	check("globalStr", globalStr, "desserts")

	// Effects happen, and as often as the program says.
	check("effect", effect(1)+effect(1), 3)
	check("counter", counter, 2)
	table[1] = 50
	check("readsGlobal", readsGlobal(1), 100)
	check("deferred", deferred(1), 4)
	check("closure", closure(1), 2)
	check("viaIface", viaIface(1), 1)
	check("maps", maps(4), 4)
	check("notInlined", notInlined(1)+notInlined(2), 3)
	check("counter2", counter, 4)
	check("deep", deep(100000), 100000)
	check("infNaN", math.IsNaN(infNaN(1)), true)
	check("inf", math.IsInf(run(f64)(0), 1), math.IsInf(f64(0), 1))
	check("negZero", math.Signbit(negZero(1)), true)

	// Panics happen when the program runs.
	check("divides", panics(func() { divides(1, 0) }), "runtime error: integer divide by zero")
	x := 0
	check("divides2", panics(func() { x = divides(1, 0) }), "runtime error: integer divide by zero")
	check("indexes", panics(func() { x = indexes(4) }), "runtime error: index out of range [4] with length 4")
	_ = x

	if len(os.Args) > 5 {
		x = forever(1) // the compiler gives up
	}

	// Arrays and structs of numbers and strings.
	check("squares", squares(3), run(squares)(3))
	check("globalSquares", globalSquares, run(squares)(4))
	sq := squares(5)
	sq[0] = 77
	check("squares again", squares(5), run(squares)(5))
	check("crc", crcOf("hello"), run(crcOf)("hello"))
	check("mkPoint", mkPoint(3), run(mkPoint)(3))
	check("mkPoint.sum", mkPoint(4).sum(), run(mkPoint)(4).sum())
	check("mkPadded", mkPadded(4), run(mkPadded)(4))
	check("big", big(1)[5000], 5001)

	locals()

	if failed {
		os.Exit(1)
	}
}

func sumPt(p *point) int { p.x++; return p.x + p.y }
func bumpInt(p *int) int { *p++; return *p }
func incAll(s []int) {
	for i := range s {
		s[i]++
	}
}
func sumSlice(s []int) int {
	t := 0
	for _, x := range s {
		t += x
	}
	return t
}

func gotoLoop() int {
	k, t, i := 0, 0, 0
loop:
	t += bumpInt(&k)
	i++
	if i < 3 {
		goto loop
	}
	return t
}

// locals checks the calls whose arguments are variables that hold
// what their declarations gave them, and those that do not.
func locals() {
	check("pointer to literal", sumPt(&point{x: 1, y: 2}), run(sumPt)(&point{x: 1, y: 2}))
	a := point{x: 3, y: 4}
	check("address of local", sumPt(&a), 8)

	b := point{x: 1}
	r1 := sumPt(&b)
	r2 := sumPt(&b)
	check("local used twice", r1*10+r2, 23)

	k, t := 0, 0
	for i := 0; i < 3; i++ {
		t += bumpInt(&k)
	}
	check("local in a loop", t, 6)
	t = 0
	for i := 0; i < 3; i++ {
		k2 := 10
		t += bumpInt(&k2)
	}
	check("local of a loop", t, 33)
	t = 0
	for k3 := 0; t < 5; {
		t += bumpInt(&k3)
	}
	check("local of a loop's init", t, 6)
	check("goto", gotoLoop(), 6)

	s := []int{1, 2, 3}
	incAll(s)
	check("slice changed", sumSlice(s), 9)
	s2 := []int{1, 2, 3}
	check("slice", sumSlice(s2), 6)

	n := 10
	check("constant local", fib(n)+fib(n), 110)
	m := 5
	m++
	check("assigned local", fib(m), 8)

	var c point
	if len(os.Args) > 5 {
		c = point{x: 100}
	}
	c.y = 1
	check("filled in a branch", sumPt(&c), 2)
	var d point
	d = point{}
	d.x = 5
	d.y = 6
	check("filled", sumPt(&d), 12)
	var e point
	e.y = 6
	for i := 0; i < 2; i++ {
		e.y++
	}
	e.x = 1
	check("filled around a loop", sumPt(&e), 10)

	k4 := 0
	f := func() { k4 = 5 }
	f()
	check("captured", bumpInt(&k4), 6)

	arr := [4]int{1, 2, 3, 4}
	check("array element", bumpInt(&arr[2]), 4)
}

func hashInt(s string) int { return int(hash(s)) }
