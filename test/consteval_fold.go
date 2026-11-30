// errorcheck -0 -d=consteval=2

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test which calls the compiler evaluates.

package p

import "testing"

func fib(n int) int {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}

func hash(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return h
}

func squares() (t [4]int) {
	for i := range t {
		t[i] = i * i
	}
	return
}

type point struct{ x, y int }

func (p point) add(q point) point { return point{p.x + q.x, p.y + q.y} }

var counter int

func count(n int) int { counter += n; return counter }

//go:noinline
func kept(n int) int { return n + 1 }

func forever(n int) int {
	for n != 0 {
		n |= 1
	}
	return n
}

func slice(n int) []int { return make([]int, n) }

var (
	a = fib(10)       // ERROR "consteval: fib\(10\) = 55 "
	b = hash("hello") // ERROR "consteval: hash\(.hello.\) = uint32\(1335831723\) "
	c = squares()     // ERROR "consteval: squares\(\) = \[4\]int{...} "
	d = count(1)      // ERROR "consteval: count\(1\) not evaluated: global variable"
	e = kept(1)
	f = slice(3)
)

func use(x int) int {
	fib(10) // a statement
	defer fib(11)
	x += fib(x)
	x += fib(fib(7))                    // ERROR "consteval: fib\(7\) = 13 " "consteval: fib\(13\) = 233 "
	x += point{1, 2}.add(point{3, 4}).x // ERROR "consteval: point.add\(point{...}, point{...}\) = point{...} "
	x += 1 / fib(0)                     // ERROR "consteval: fib\(0\) = 0 "
	x += forever(1)                     // ERROR "consteval: forever\(1\) not evaluated: out of budget"
	x += forever(2)                     // not tried again
	return x
}

func Benchmark(b *testing.B) {
	for b.Loop() {
		_ = fib(10)
	}
}
