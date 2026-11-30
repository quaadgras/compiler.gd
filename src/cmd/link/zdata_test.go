// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"debug/buildinfo"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"internal/testenv"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64", "windows/amd64":
	default:
		t.Skip("-zdata is not for this system")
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
		if runtime.GOOS == "linux" {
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
		}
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

// Executables for other systems are well-formed.
func TestZdataCross(t *testing.T) {
	testenv.MustHaveGoBuild(t)
	if testing.Short() {
		t.Skip("links for several systems")
	}
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "x.go")
	if err := os.WriteFile(src, []byte(zdataProg), 0o666); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"linux/arm64", "windows/amd64", "darwin/amd64", "darwin/arm64"} {
		for _, flags := range []string{"-zdata", "-s -w -zdata"} {
			goos, goarch, _ := strings.Cut(target, "/")
			exe := filepath.Join(dir, goos+goarch)
			cmd := testenv.Command(t, testenv.GoToolPath(t), "build", "-ldflags="+flags, "-o", exe, src)
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s %q: %v\n%s", target, flags, err, out)
				continue
			}
			if bi, err := buildinfo.ReadFile(exe); err != nil || bi.GoVersion == "" {
				t.Errorf("%s %q: no build information: %v", target, flags, err)
			}
			switch goos {
			case "windows":
				f, err := pe.Open(exe)
				if err != nil {
					t.Fatal(err)
				}
				if f.Section(".zdata") == nil || f.Section(".rdata").Size != 0 {
					t.Errorf("%s %q: data is not compressed", target, flags)
				}
				// The loader wants sections one after the other.
				next := uint32(0x1000)
				for _, s := range f.Sections {
					if s.VirtualAddress != next {
						t.Errorf("%s %q: %s is at %#x, not %#x", target, flags, s.Name, s.VirtualAddress, next)
					}
					next = s.VirtualAddress + (max(s.VirtualSize, 1)+0xfff)&^0xfff
				}
				if n := f.OptionalHeader.(*pe.OptionalHeader64).SizeOfImage; n != next {
					t.Errorf("%s %q: the image ends at %#x, not %#x", target, flags, n, next)
				}
				if syms, err := f.ImportedSymbols(); err != nil || len(syms) == 0 {
					t.Errorf("%s %q: no imports: %v", target, flags, err)
				}
				f.Close()
			case "darwin":
				f, err := macho.Open(exe)
				if err != nil {
					t.Fatal(err)
				}
				if f.Segment("__ZDATA") == nil || f.Segment("__RODATA_Z") == nil {
					t.Errorf("%s %q: data is not compressed", target, flags)
				}
				var addr, off uint64
				for _, l := range f.Loads {
					s, ok := l.(*macho.Segment)
					if !ok || s.Name == "__DWARF" {
						continue
					}
					if s.Addr < addr || s.Filesz != 0 && s.Offset < off {
						t.Errorf("%s %q: segment %s overlaps another", target, flags, s.Name)
					}
					addr = s.Addr + s.Memsz
					if s.Filesz != 0 {
						off = s.Offset + s.Filesz
					}
				}
				for _, y := range f.Symtab.Syms {
					if y.Sect == 0 {
						continue
					}
					if s := f.Sections[y.Sect-1]; y.Value < s.Addr || y.Value > s.Addr+s.Size {
						t.Errorf("%s %q: symbol %s at %#x is not in %s", target, flags, y.Name, y.Value, s.Name)
						break
					}
				}
				f.Close()
			}
		}
	}
}
