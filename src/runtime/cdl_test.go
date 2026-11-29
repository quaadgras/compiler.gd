// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && amd64

package runtime_test

import (
	"hash/crc32"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"
)

const rtldNow = 2

func dlopenOrSkip(t *testing.T, name string) uintptr {
	h := runtime.Dlopen(name, rtldNow)
	if h == 0 {
		t.Skipf("dlopen %s: %s", name, runtime.Dlerror())
	}
	return h
}

func TestDlopenZlib(t *testing.T) {
	h := dlopenOrSkip(t, "libz.so.1")
	version := runtime.Dlsym(h, "zlibVersion")
	crc := runtime.Dlsym(h, "crc32")
	if version == 0 || crc == 0 {
		t.Fatalf("dlsym: %s", runtime.Dlerror())
	}
	v := runtime.GoStringAt(runtime.CallForeign(version))
	if !strings.HasPrefix(v, "1.") {
		t.Errorf("zlibVersion() = %q", v)
	}
	data := []byte("hello, world")
	got := uint32(runtime.CallForeign(crc, 0, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data))))
	runtime.KeepAlive(data)
	if want := crc32.ChecksumIEEE(data); got != want {
		t.Errorf("crc32 = %#x, want %#x", got, want)
	}
}

func TestDlopenAsound(t *testing.T) {
	h := dlopenOrSkip(t, "libasound.so.2")
	fn := runtime.Dlsym(h, "snd_asoundlib_version")
	if fn == 0 {
		t.Fatalf("dlsym: %s", runtime.Dlerror())
	}
	if v := runtime.GoStringAt(runtime.CallForeign(fn)); !strings.HasPrefix(v, "1.") {
		t.Errorf("snd_asoundlib_version() = %q", v)
	}
}

func TestDlopenMissing(t *testing.T) {
	if h := runtime.Dlopen("libnosuchlibrary.so.9", rtldNow); h != 0 {
		t.Fatalf("dlopen of a missing library = %#x", h)
	}
	if e := runtime.Dlerror(); !strings.Contains(e, "libnosuchlibrary") {
		t.Errorf("dlerror() = %q", e)
	}
}

func TestDlopenConcurrent(t *testing.T) {
	h := dlopenOrSkip(t, "libz.so.1")
	crc := runtime.Dlsym(h, "crc32")
	var wg sync.WaitGroup
	for g := 0; g < 100; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			data := []byte(strings.Repeat("x", g+1))
			want := crc32.ChecksumIEEE(data)
			for i := 0; i < 200; i++ {
				if got := uint32(runtime.CallForeign(crc, 0, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))); got != want {
					t.Errorf("crc32 = %#x, want %#x", got, want)
					return
				}
				if i%50 == 0 {
					runtime.GC()
				}
			}
			runtime.KeepAlive(data)
		}(g)
	}
	wg.Wait()
}

// TestDlopenManyThreads makes calls from more threads than the helper
// parked for them: the threads after the first 63 are given thread
// pointers that the helper makes on demand.
func TestDlopenManyThreads(t *testing.T) {
	h := dlopenOrSkip(t, "libz.so.1")
	crc := runtime.Dlsym(h, "crc32")
	data := []byte("many threads")
	want := crc32.ChecksumIEEE(data)
	const n = 100
	var start, done sync.WaitGroup
	start.Add(n)
	done.Add(n)
	release := make(chan struct{})
	for g := 0; g < n; g++ {
		go func() {
			defer done.Done()
			runtime.LockOSThread() // one thread each, kept until the goroutine ends
			start.Done()
			<-release
			if got := uint32(runtime.CallForeign(crc, 0, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))); got != want {
				t.Errorf("crc32 = %#x, want %#x", got, want)
			}
		}()
	}
	start.Wait()
	close(release)
	done.Wait()
	runtime.KeepAlive(data)
}

var zstreamSink *[14]uintptr

// TestDlopenCallback: a library of dlopen's calls functions of the
// program's back (zlib's allocator, which deflateInit_ and deflate
// call), with its libc's thread pointer switched for the call and Go's
// for the callback.
func TestDlopenCallback(t *testing.T) {
	h := dlopenOrSkip(t, "libz.so.1")
	version := runtime.Dlsym(h, "zlibVersion")
	initFn := runtime.Dlsym(h, "deflateInit_")
	deflate := runtime.Dlsym(h, "deflate")
	end := runtime.Dlsym(h, "deflateEnd")
	if version == 0 || initFn == 0 || deflate == 0 || end == 0 {
		t.Fatalf("dlsym: %s", runtime.Dlerror())
	}
	// The allocator: from Go's memory, kept until the test ends.
	var blocks [][]byte
	var allocs, frees int
	zalloc := runtime.CNewCallback(func(a [6]uintptr) uintptr {
		growNative(50)
		runtime.GC()
		b := make([]byte, a[1]*a[2])
		blocks = append(blocks, b)
		allocs++
		return uintptr(unsafe.Pointer(&b[0]))
	})
	zfree := runtime.CNewCallback(func(a [6]uintptr) uintptr {
		frees++
		return 0
	})
	// A z_stream (112 bytes): zalloc at 64, zfree at 72. Of the heap,
	// as what is passed to native code that calls back has to be: a
	// callback may move the goroutine's stack.
	strm := new([14]uintptr)
	zstreamSink = strm
	strm[8], strm[9] = zalloc, zfree
	if r := int32(runtime.CallForeign(initFn, uintptr(unsafe.Pointer(strm)), 6, runtime.CallForeign(version), unsafe.Sizeof(*strm))); r != 0 {
		t.Fatalf("deflateInit_ = %d", r)
	}
	in := []byte(strings.Repeat("callback ", 100))
	out := make([]byte, 1024)
	strm[0], strm[1] = uintptr(unsafe.Pointer(&in[0])), uintptr(len(in))
	strm[3], strm[4] = uintptr(unsafe.Pointer(&out[0])), uintptr(len(out))
	if r := int32(runtime.CallForeign(deflate, uintptr(unsafe.Pointer(strm)), 4 /* Z_FINISH */)); r != 1 {
		t.Errorf("deflate = %d, want Z_STREAM_END", r)
	}
	runtime.CallForeign(end, uintptr(unsafe.Pointer(strm)))
	runtime.KeepAlive(in)
	runtime.KeepAlive(out)
	runtime.KeepAlive(blocks)
	runtime.KeepAlive(strm)
	if allocs == 0 || frees != allocs {
		t.Errorf("%d allocations, %d frees", allocs, frees)
	}
	if n := strm[5]; n == 0 || n >= uintptr(len(in)) {
		t.Errorf("deflate wrote %d bytes of %d", n, len(in))
	}
}

// TestDlopenCallbackThread: native code calls back on threads of its
// own (pthread_create's), which have no M until the callback.
func TestDlopenCallbackThread(t *testing.T) {
	libc := runtime.Dlopen("libc.so.6", rtldNow)
	if libc == 0 {
		libc = dlopenOrSkip(t, "libc.so")
	}
	create := runtime.Dlsym(libc, "pthread_create")
	join := runtime.Dlsym(libc, "pthread_join")
	if create == 0 || join == 0 {
		t.Fatalf("dlsym: %s", runtime.Dlerror())
	}
	var sum atomic.Int64
	start := runtime.CNewCallback(func(a [6]uintptr) uintptr {
		growNative(50)
		b := make([]byte, 1<<16)
		runtime.GC()
		sum.Add(int64(a[0]))
		runtime.KeepAlive(b)
		return a[0] * 2
	})
	threads := new([16]uintptr)
	results := new([16]uintptr)
	threadSink, resultSink = threads, results
	for round := 0; round < 4; round++ {
		for i := range threads {
			if r := runtime.CallForeign(create, uintptr(unsafe.Pointer(&threads[i])), 0, start, uintptr(i+1)); r != 0 {
				t.Fatalf("pthread_create = %d", r)
			}
		}
		for i := range threads {
			if r := runtime.CallForeign(join, threads[i], uintptr(unsafe.Pointer(&results[i]))); r != 0 {
				t.Fatalf("pthread_join = %d", r)
			}
			if results[i] != uintptr(2*(i+1)) {
				t.Errorf("thread %d returned %d", i, results[i])
			}
		}
	}
	if got, want := sum.Load(), int64(4*16*17/2); got != want {
		t.Errorf("sum %d, want %d", got, want)
	}
}

var threadSink, resultSink *[16]uintptr

// TestDlopenProgname: what libraries take the program's name from (Mesa
// does), which musl's start sets, is set however the program started.
func TestDlopenProgname(t *testing.T) {
	libc := runtime.Dlopen("libc.so.6", rtldNow)
	if libc == 0 {
		libc = dlopenOrSkip(t, "libc.so")
	}
	p := runtime.Dlsym(libc, "program_invocation_name")
	if p == 0 {
		t.Skip("no program_invocation_name")
	}
	if name := *(*uintptr)(unsafe.Pointer(p)); name == 0 {
		t.Errorf("program_invocation_name is nil")
	} else if s := runtime.GoStringAt(name); !strings.HasSuffix(s, ".test") {
		t.Errorf("program_invocation_name = %q", s)
	}
}
