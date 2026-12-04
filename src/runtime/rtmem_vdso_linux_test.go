// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build linux && (386 || amd64 || arm || arm64 || loong64 || mips64 || mips64le || ppc64 || ppc64le || riscv64 || s390x)

package runtime_test

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
)

// TestRtVvar checks that the runtime finds the vdso's data where
// /proc/self/maps has it: what is below is the program's to map.
func TestRtVvar(t *testing.T) {
	data, vdso := runtime.RtVvar()
	if vdso == 0 {
		t.Skip("no vdso")
	}
	maps, err := os.ReadFile("/proc/self/maps")
	if err != nil {
		t.Skip(err)
	}
	want := vdso
	var runStart, runEnd uintptr
	for _, line := range strings.Split(string(maps), "\n") {
		var lo, hi uintptr
		if _, err := fmt.Sscanf(line, "%x-%x", &lo, &hi); err != nil {
			continue
		}
		f := strings.Fields(line)
		if !strings.HasPrefix(f[len(f)-1], "[vvar") {
			runStart, runEnd = 0, 0
			continue
		}
		if runStart == 0 || runEnd != lo {
			runStart = lo
		}
		runEnd = hi
		if hi == vdso {
			want = runStart
		}
	}
	if data != want {
		t.Errorf("the vdso's data begins at %#x, /proc/self/maps has %#x (vdso at %#x)", data, want, vdso)
	}
	t.Logf("data %#x, vdso %#x", data, vdso)
}
