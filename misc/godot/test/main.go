package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

//gd:unsafe test_add
func add(a, b uintptr) uintptr

//gd:unsafe test_mixed
func mixed(a int8, b uint16, c int32, d float32, e float64, p unsafe.Pointer, s string) int32

//gd:unsafe test_many
func many(a, b, c, d, e, f, g, h, i, j uintptr, x float64) uintptr

//gd:unsafe test_pair
func pair(a uintptr) (lo, hi uintptr)

//gd:unsafe test_sqrt
func sqrt(x float64) float64

//gd:unsafe test_half
func half(x float32) float32

type vec2 struct{ X, Y float32 }

//gd:unsafe test_vec2
func mkvec2(x, y float32) vec2

//gd:unsafe test_none
func none()

//gd:unsafe *
func indirect(a, b uintptr, fn uintptr) uintptr

//gd:unsafe test_callback
func callback(n uintptr, frame unsafe.Pointer, times uintptr) uintptr

//gd:unsafe test_callback_thread
func callbackThread(n uintptr, times uintptr) uintptr

//gd:unsafe test_addr
func addr() uintptr

//go:noinline
func leaf(p *node) int {
	return p.v
}

type node struct {
	next *node
	v    int
}

// isNil is whether f panics with a nil pointer dereference.
func isNil(f func() int) (is bool) {
	defer func() {
		if e, ok := recover().(runtime.Error); ok {
			is = strings.Contains(e.Error(), "nil pointer dereference")
		}
	}()
	f()
	return false
}

func check(name string, ok bool) {
	if !ok {
		fmt.Println("FAIL", name)
		os.Exit(1)
	}
}

func main() {
	check("add", add(40, 2) == 42)
	x := int64(7)
	check("mixed", mixed(-3, 65535, -100000, 1.5, 2.25, unsafe.Pointer(&x), "hello") == -3+65535-100000+1+2+7+5+'h')
	check("many", many(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 0.5) == 1+2*2+3*3+4*4+5*5+6*6+7*7+8*8+9*9+10*10+1)
	lo, hi := pair(5)
	check("pair", lo == 6 && hi == 10)
	check("sqrt", sqrt(81) == 9)
	check("half", half(3) == 1.5)
	check("vec2", mkvec2(1.5, -2) == vec2{1.5, -2})
	none()
	check("indirect", indirect(20, 22, addr()) == 42)
	// The engine calls the program: in a call, in a call in such a call
	// (which grows the stack), and on a thread of its own.
	var depth func(n int) int
	depth = func(n int) int {
		var pad [1024]byte
		if n == 0 {
			return int(pad[0])
		}
		return depth(n-1) + 1 + int(pad[n%1024])
	}
	var nested uintptr
	nested = syscall.NewCallback(func(frame unsafe.Pointer) {
		p := (*[2]uintptr)(frame)
		if p[0] > 0 {
			q := [2]uintptr{p[0] - 1, 0}
			callback(nested, unsafe.Pointer(&q), 1)
			p[1] = q[1] + uintptr(depth(200))
		} else {
			p[1] = 1
			runtime.GC()
		}
	})
	q := [2]uintptr{20, 0}
	check("callback", callback(nested, unsafe.Pointer(&q), 1) == 1 && q[1] == 1+20*200)
	var count atomic.Int64
	words := syscall.NewCallbackWords(func(a, b, c, d, e, f uintptr) uintptr {
		count.Add(1)
		return a + b + c + d + e + f
	})
	w := [6]uintptr{1, 2, 3, 4, 5, 6}
	check("words", callback(words, unsafe.Pointer(&w), 1000) == 1000 && w[0] == 21 && count.Load() == 1000)
	check("thread", callbackThread(words, 50000) == 50000*21 && count.Load() == 51000)
	// A nil pointer is a panic, which is recovered from: in a function
	// that calls nothing else, by a field far in, by a method value, in a
	// call of a nil func, and in a function that the engine called.
	type big struct {
		pad [1 << 16]byte
		x   int
	}
	var np *node
	var bp *big
	var fn func() int
	var iface interface{ Error() string }
	nils := []func() int{
		func() int { return leaf(np) },
		func() int { return bp.x },
		func() int { np.v = 1; return 0 },
		func() int { return fn() },
		func() int { return len(iface.Error()) },
		func() int { return np.next.v },
	}
	for i, f := range nils {
		check(fmt.Sprint("nil ", i), isNil(f))
	}
	inCallback := syscall.NewCallback(func(frame unsafe.Pointer) {
		*(*uintptr)(frame) = 0
		if isNil(func() int { return leaf(np) }) {
			*(*uintptr)(frame) = 7
		}
	})
	var got [2]uintptr
	callback(inCallback, unsafe.Pointer(&got), 1)
	check("nil in a callback", got[0] == 7)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := uintptr(0); i < 200000; i++ {
				if add(i, uintptr(g)) != i+uintptr(g) {
					panic("add")
				}
				if i%1000 == 0 {
					_ = make([]byte, 1<<16)
				}
			}
		}()
	}
	wg.Wait()
	fmt.Println("PASS")
}
