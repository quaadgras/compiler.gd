// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"internal/cpu"
	"internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestSimd compares the output of the programs of testdata/simd, which
// use vectors, with gcc's and g++'s. They are built with
// GOEXPERIMENT=simd, and so is all of the library: not in short mode.
func TestSimd(t *testing.T) {
	if testing.Short() || runtime.GOARCH != "amd64" || !cpu.X86.HasAVX {
		t.Skip("not in short mode, and only with AVX")
	}
	testenv.MustHaveGoBuild(t)
	files, err := filepath.Glob("testdata/simd/*")
	if err != nil || len(files) == 0 {
		t.Fatalf("no tests: %v", err)
	}
	run := func(t *testing.T, dir, name string, args ...string) string {
		cmd := testenv.Command(t, name, args...)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "GOEXPERIMENT=simd")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		return string(out)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			t.Parallel()
			gcc := "gcc"
			if strings.HasSuffix(f, ".cc") {
				gcc = "g++"
			}
			if _, err := exec.LookPath(gcc); err != nil {
				t.Skip(err)
			}
			f, err := filepath.Abs(f)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module cctest\n\ngo 1.27\n"), 0o666); err != nil {
				t.Fatal(err)
			}
			run(t, dir, gcc, "-O1", "-w", "-msse4.2", "-ffp-contract=off", "-o", "want.exe", f)
			want := run(t, dir, "./want.exe")
			goTool := testenv.GoToolPath(t)
			run(t, dir, goTool, "tool", "cc", "-main", "-o", "c.go", f)
			run(t, dir, goTool, "build", "-o", "got.exe", ".")
			if got := run(t, dir, "./got.exe"); got != want {
				w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
				for i := range min(len(w), len(g)) {
					if w[i] != g[i] {
						t.Fatalf("line %d is %q, and %q with %s", i+1, g[i], w[i], gcc)
					}
				}
				t.Fatalf("%d lines, and %d with %s", len(g), len(w), gcc)
			}
		})
	}
}
