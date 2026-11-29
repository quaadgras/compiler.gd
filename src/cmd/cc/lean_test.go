// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"debug/elf"
	"internal/testenv"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestLeanImplied checks that the linker's -s -w leaves out of the
// function table what it has of C's functions for tracebacks only, as
// -lean does for all but the runtime's, unless -lean=false is given: and
// that the program runs the same.
func TestLeanImplied(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads the function table of an ELF file")
	}
	testenv.MustHaveGoBuild(t)
	dir := module(t, "testdata/programs/unionglobals.c", true)
	build := func(name, ldflags string) (string, uint64) {
		bin := filepath.Join(dir, name)
		cmd := exec.Command(testenv.GoToolPath(t), "build", "-ldflags="+ldflags, "-o", bin, ".")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build -ldflags=%q: %v\n%s", ldflags, err, out)
		}
		f, err := elf.Open(bin)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		sec := f.Section(".gopclntab")
		if sec == nil {
			t.Fatalf("-ldflags=%q: no .gopclntab", ldflags)
		}
		out, err := exec.Command(bin).CombinedOutput()
		if err != nil {
			t.Fatalf("-ldflags=%q: %v\n%s", ldflags, err, out)
		}
		return string(out), sec.Size
	}
	fullOut, full := build("full", "-s -w -lean=false")
	impliedOut, implied := build("implied", "-s -w")
	leanOut, lean := build("lean", "-lean -s -w")
	if impliedOut != fullOut || leanOut != fullOut {
		t.Errorf("the programs print different things:\n-lean=false:\n%s\n-s -w:\n%s\n-lean:\n%s", fullOut, impliedOut, leanOut)
	}
	if !(lean <= implied && implied < full) {
		t.Errorf(".gopclntab: %d bytes with -lean, %d with -s -w, %d with -lean=false: want them in that order", lean, implied, full)
	}
	if strings.TrimSpace(fullOut) == "" {
		t.Errorf("the program printed nothing")
	}
}
