// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"debug/buildinfo"
	"debug/elf"
	"internal/testenv"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const zdataProg = `
package main

import (
	"fmt"
	"os"
	"reflect"
	"runtime"
	"runtime/debug"
	"unsafe"
)

type T struct {
	A int
	B map[string]int
}

var table = [1 << 15]int{100: 1, 20000: 2}
var m = map[string]int{"a": 1}
var ptr = &table[20000]

func rec(n int) int {
	var x [200]byte
	x[n%200] = 1
	if n == 0 {
		return 0
	}
	return rec(n-1) + int(x[n%200])
}

func main() {
	c := make(chan int)
	go func() { c <- rec(10000) }() // grows its stack
	runtime.GC()
	fmt.Println(<-c, table[100], *ptr, m, reflect.TypeOf(T{}), T{}, os.Args[1:])
	// Read-only data is read-only.
	debug.SetPanicOnFault(true)
	defer func() { fmt.Println(recover() != nil) }()
	s := "constant string that is long enough to be in memory"
	*unsafe.StringData(s) = 1
	fmt.Println("wrote", s)
}
`

func TestZdata(t *testing.T) {
	testenv.MustHaveGoBuild(t)
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("-zdata is for linux/amd64 and linux/arm64")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "x.go")
	if err := os.WriteFile(src, []byte(zdataProg), 0o666); err != nil {
		t.Fatal(err)
	}
	var sizes []int64
	for _, flags := range []string{"", "-zdata", "-s -w -zdata"} {
		exe := filepath.Join(dir, "x.exe")
		cmd := testenv.Command(t, testenv.GoToolPath(t), "build", "-ldflags="+flags, "-o", exe, src)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%q: %v\n%s", flags, err, out)
		}
		out, err := testenv.Command(t, exe, "x").CombinedOutput()
		const want = "10000 1 2 map[a:1] main.T {0 map[]} [x]\ntrue\n"
		if err != nil || string(out) != want {
			t.Errorf("%q: %v\ngot %q\nwant %q", flags, err, out, want)
		}
		if bi, err := buildinfo.ReadFile(exe); err != nil || bi.GoVersion == "" {
			t.Errorf("%q: no build information: %v", flags, err)
		}
		f, err := elf.Open(exe)
		if err != nil {
			t.Fatal(err)
		}
		if syms, err := f.Symbols(); flags == "-zdata" && len(syms) == 0 {
			t.Errorf("%q: no symbols: %v", flags, err)
		}
		if _, err := f.DWARF(); flags == "-zdata" && err != nil {
			t.Errorf("%q: no DWARF: %v", flags, err)
		}
		f.Close()
		fi, err := os.Stat(exe)
		if err != nil {
			t.Fatal(err)
		}
		sizes = append(sizes, fi.Size())
	}
	if sizes[1] >= sizes[0] {
		t.Errorf("-zdata made a program of %d bytes of one of %d", sizes[1], sizes[0])
	}
}
