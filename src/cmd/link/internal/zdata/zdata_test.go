// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package zdata

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func roundTrip(t *testing.T, name string, src []byte) {
	t.Helper()
	z := Compress(src)
	dst := make([]byte, len(src))
	if !Decompress(dst, z) || !bytes.Equal(dst, src) {
		i := 0
		for i < len(src) && src[i] == dst[i] {
			i++
		}
		t.Fatalf("%s: differs at %d of %d", name, i, len(src))
	}
}

func TestRoundTrip(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for n := 0; n < 40; n++ {
		roundTrip(t, "zeros", make([]byte, n))
		b := make([]byte, n)
		r.Read(b)
		roundTrip(t, "random", b)
	}
	for _, n := range []int{blockSize - 1, blockSize, blockSize + 1, 3*blockSize + 17, ChunkSize} {
		roundTrip(t, "zeros", make([]byte, n))
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(i >> 3)
		}
		roundTrip(t, "ramp", b)
		for i := range b {
			b[i] = byte(min(r.ExpFloat64()*10, 255))
		}
		roundTrip(t, "skewed", b)
		for i := 0; i < n; {
			l := r.Intn(300)
			if i > 0 && r.Intn(2) == 0 {
				o := 1 + r.Intn(i)
				for ; l > 0 && i < n; l, i = l-1, i+1 {
					b[i] = b[i-o]
				}
			} else {
				for ; l > 0 && i < n; l, i = l-1, i+1 {
					b[i] = byte(r.Intn(256))
				}
			}
		}
		roundTrip(t, "copies", b)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Skip(err)
	}
	for len(b) > 0 {
		n := min(len(b), ChunkSize)
		roundTrip(t, "executable", b[:n])
		b = b[n:]
		if testing.Short() {
			break
		}
	}
}

// Damaged data may decompress to anything, but within bounds and in time.
func TestDamaged(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	src := make([]byte, 5000)
	for i := range src {
		src[i] = byte(r.Intn(8) * (i & 4))
	}
	z := Compress(src)
	dst := make([]byte, len(src))
	for n := 0; n < 20000; n++ {
		b := bytes.Clone(z)
		for k := r.Intn(4); k >= 0; k-- {
			b[r.Intn(len(b))] = byte(r.Intn(256))
		}
		Decompress(dst, b[:r.Intn(len(b)+1)])
	}
}

// The runtime's decoder is this package's.
func TestSameDecoder(t *testing.T) {
	body := func(name string) string {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Skip(err)
		}
		_, after, ok := bytes.Cut(b, []byte("\npackage "))
		if !ok {
			t.Fatalf("%s: no package clause", name)
		}
		_, after, _ = bytes.Cut(after, []byte("\n"))
		return string(after)
	}
	if body("decode.go") != body(filepath.Join(runtime.GOROOT(), "src/runtime/zdata.go")) {
		t.Error("decode.go differs from runtime/zdata.go")
	}
}

func BenchmarkDecompress(b *testing.B) {
	src := make([]byte, 0)
	name := os.Getenv("ZDATA_FILE")
	if name == "" {
		name, _ = os.Executable()
	}
	src, _ = os.ReadFile(name)
	var zs, ds [][]byte
	raw, comp := 0, 0
	for len(src) > 0 {
		n := min(len(src), ChunkSize)
		z := Compress(src[:n])
		zs, ds = append(zs, z), append(ds, make([]byte, n))
		raw += n
		comp += len(z)
		src = src[n:]
	}
	b.SetBytes(int64(raw))
	b.ReportMetric(float64(raw)/float64(comp), "ratio")
	for b.Loop() {
		for i, z := range zs {
			if !Decompress(ds[i], z) {
				b.Fatal("bad")
			}
		}
	}
}
