// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"cmd/cc/host"
	"internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestNative compares what the programs of testdata/native print, which
// load native libraries with dlopen and call them, with gcc's: in a
// static program (the runtime's borrowed loader) and in one with cgo
// (the libc's dlopen).
func TestNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native code is called on linux/amd64 only")
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("no gcc")
	}
	testenv.MustHaveGoRun(t)
	files, _ := filepath.Glob("testdata/native/*.c")
	if len(files) == 0 {
		t.Fatal("no tests")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "want")
			if out, err := exec.Command(gcc, "-w", "-o", bin, f, "-ldl").CombinedOutput(); err != nil {
				t.Fatalf("gcc: %v\n%s", err, out)
			}
			want, err := exec.Command(bin).Output()
			if err != nil {
				t.Skipf("the library is not there: %v\n%s", err, want)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module cctest\n\ngo 1.27\n"), 0o666); err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			if st, err := host.Run([]string{"-main", "-o", filepath.Join(dir, "c.go"), f}, &stderr, &stderr); err != nil || st != 0 {
				t.Fatalf("cc: status %d %v\n%s", st, err, &stderr)
			}
			for _, cgo := range []string{"0", "1"} {
				if cgo == "1" {
					// A package of the program's with cgo's:
					// the runtime's dlopen is the libc's.
					if err := os.WriteFile(filepath.Join(dir, "cgo.go"), []byte("package main\n\nimport \"C\"\n"), 0o666); err != nil {
						t.Fatal(err)
					}
				}
				got := goRun(t, dir, "CGO_ENABLED="+cgo)
				if got != string(want) {
					t.Errorf("CGO_ENABLED=%s: output differs from gcc's\ngot:\n%s\nwant:\n%s", cgo, got, want)
				}
				if strings.Contains(got, "dlopen:") {
					t.Logf("CGO_ENABLED=%s: %s", cgo, got)
				}
			}
		})
	}
}

// TestNativeSignals runs a program whose native code is interrupted by
// signals, the profiler's: with the processor's instructions for FS,
// which leave the signals unblocked while a library's thread pointer is
// in FS (runtime.cFSGSBase), and with the system calls that block them.
func TestNativeSignals(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native code is called on linux/amd64 only")
	}
	testenv.MustHaveGoRun(t)
	for _, test := range []struct{ file, want string }{
		{"sig.c", "sum 50327146500\n"},
		{"thread.c", "create 0\nkill 0\nkill 0\nkill 0\njoin 0\nsum 600000\n"},
	} {
		t.Run(test.file, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module cctest\n\ngo 1.27\n"), 0o666); err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			if st, err := host.Run([]string{"-main", "-o", filepath.Join(dir, "c.go"), "testdata/nativesig/" + test.file}, &stderr, &stderr); err != nil || st != 0 {
				t.Fatalf("cc: status %d %v\n%s", st, err, &stderr)
			}
			prof := "package main\n\nimport (\n\t\"io\"\n\t\"runtime/pprof\"\n)\n\nfunc init() { pprof.StartCPUProfile(io.Discard) }\n"
			if err := os.WriteFile(filepath.Join(dir, "prof.go"), []byte(prof), 0o666); err != nil {
				t.Fatal(err)
			}
			for _, mode := range []string{"0", "1"} {
				if got := goRun(t, dir, "CGO_ENABLED=0", "GODEBUG=cnativesyscall="+mode); got != test.want {
					if strings.Contains(got, "dlopen:") {
						t.Skipf("the library is not there: %s", got)
					}
					t.Errorf("cnativesyscall=%s: got %q, want %q", mode, got, test.want)
				}
			}
		})
	}
}

// TestNativeThread runs a program that a thread of a library's own calls
// back, and that calls the library again from there, with signals coming to
// the thread meanwhile, and compares what it prints with gcc's.
func TestNativeThread(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native code is called on linux/amd64 only")
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("no gcc")
	}
	testenv.MustHaveGoRun(t)
	dir := t.TempDir()
	lib, bin := filepath.Join(dir, "libnative.so"), filepath.Join(dir, "want")
	for _, args := range [][]string{
		{"-w", "-O1", "-shared", "-fPIC", "-o", lib, "testdata/nativethread/lib.c", "-lpthread"},
		{"-w", "-o", bin, "testdata/nativethread/main.c", "-ldl"},
	} {
		if out, err := exec.Command(gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
	}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "NATIVE_LIB="+lib)
	want, err := cmd.Output()
	if err != nil {
		t.Fatalf("gcc's program: %v\n%s", err, want)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module cctest\n\ngo 1.27\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if st, err := host.Run([]string{"-main", "-o", filepath.Join(dir, "c.go"), "testdata/nativethread/main.c"}, &stderr, &stderr); err != nil || st != 0 {
		t.Fatalf("cc: status %d %v\n%s", st, err, &stderr)
	}
	for _, cgo := range []string{"0", "1"} {
		if cgo == "1" {
			if err := os.WriteFile(filepath.Join(dir, "cgo.go"), []byte("package main\n\nimport \"C\"\n"), 0o666); err != nil {
				t.Fatal(err)
			}
		}
		for _, mode := range []string{"0", "1"} {
			if got := goRun(t, dir, "CGO_ENABLED="+cgo, "GODEBUG=cnativesyscall="+mode, "NATIVE_LIB="+lib); got != string(want) {
				t.Errorf("CGO_ENABLED=%s cnativesyscall=%s: output differs from gcc's\ngot:\n%s\nwant:\n%s", cgo, mode, got, want)
			}
		}
	}
}
