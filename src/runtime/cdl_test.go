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
