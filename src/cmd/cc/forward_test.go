// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"internal/testenv"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// TestForward checks that the methods that a table of virtual functions
// has for its entries are not in the program where they only call the
// class's function with what they were given (cmd/compile's forward.go,
// the linker's R_FORWARD): the table holds the function itself. The
// program does what it does with them (the linker's -noforward).
func TestForward(t *testing.T) {
	testenv.MustHaveGoBuild(t)
	dir := module(t, "testdata/cxx/inherit.cc", true)
	method := regexp.MustCompile(`vr_\w+\)\.V\d{4}\n`)
	var outs [2]string
	var counts [2]int
	for i, flags := range []string{"-ldflags=-noforward", "-ldflags="} {
		bin := filepath.Join(t.TempDir(), "prog")
		cmd := testenv.Command(t, testenv.GoToolPath(t), "build", flags, "-o", bin, ".")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", flags, err, out)
		}
		out, err := exec.Command(bin).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", flags, err, out)
		}
		outs[i] = string(out)
		nm, err := testenv.Command(t, testenv.GoToolPath(t), "tool", "nm", bin).CombinedOutput()
		if err != nil {
			t.Fatalf("go tool nm: %v\n%s", err, nm)
		}
		counts[i] = len(method.FindAll(nm, -1))
	}
	if outs[0] != outs[1] {
		t.Errorf("the program prints something else without its forwarding methods\nwith:\n%s\nwithout:\n%s", outs[0], outs[1])
	}
	if counts[0] == 0 {
		t.Fatalf("no methods of tables of virtual functions with -noforward: the test finds none")
	}
	if counts[1] != 0 {
		t.Errorf("%d methods of tables of virtual functions are in the program, of %d: all of this program's only forward", counts[1], counts[0])
	}
}
