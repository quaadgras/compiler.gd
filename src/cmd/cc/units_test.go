// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"fmt"
	"internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cmd/cc/internal/ccmain"
)

// unitsModule translates files as units (cc -units) into a new module,
// and returns its directory and what cc said.
func unitsModule(t *testing.T, dir string, files ...string) string {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module cctest\n\ngo 1.27\n"), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	args := append([]string{"-units", dir, "-main"}, files...)
	if code := ccmain.Run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("cc -units: exit %d\n%s", code, stderr.String())
	}
	return stderr.String()
}

// TestUnits compares with g++'s the output of a program of two C++
// files that are translated and compiled separately, and checks that a
// change to one translates that one.
func TestUnits(t *testing.T) {
	gxx, err := exec.LookPath("g++")
	if err != nil {
		t.Skip("no g++")
	}
	testenv.MustHaveGoRun(t)
	src := t.TempDir()
	for _, name := range []string{"a.cc", "b.cc", "shape.h"} {
		b, err := os.ReadFile(filepath.Join("testdata/units", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, name), b, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	a, b := filepath.Join(src, "a.cc"), filepath.Join(src, "b.cc")
	bin := filepath.Join(t.TempDir(), "want")
	if out, err := exec.Command(gxx, "-std=gnu++17", "-w", "-o", bin, a, b).CombinedOutput(); err != nil {
		t.Fatalf("g++: %v\n%s", err, out)
	}
	want, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if said := unitsModule(t, dir, a, b); !strings.Contains(said, "2 of 2 units") {
		t.Errorf("first translation: %s", said)
	}
	if got := goRun(t, dir); got != string(want) {
		t.Errorf("output differs from g++'s\ngot:\n%s\nwant:\n%s", got, want)
	}
	if said := unitsModule(t, dir, a, b); !strings.Contains(said, "0 of 2 units") {
		t.Errorf("translation with nothing changed: %s", said)
	}
	f, err := os.OpenFile(b, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("\n// changed\n")
	f.Close()
	if said := unitsModule(t, dir, a, b); !strings.Contains(said, "1 of 2 units") {
		t.Errorf("translation with one file changed: %s", said)
	}
	if got := goRun(t, dir); got != string(want) {
		t.Errorf("after a change, output differs from g++'s\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// TestUnitEscapes checks that a unit's locals whose addresses are passed
// to another unit's functions stay on the stack when those functions do
// not keep them (escape analysis across units), and that one that is
// kept is moved to the heap.
func TestUnitEscapes(t *testing.T) {
	gxx, err := exec.LookPath("g++")
	if err != nil {
		t.Skip("no g++")
	}
	testenv.MustHaveGoBuild(t)
	// b.cc is given a function of a name of its own, so that its unit is
	// compiled (and its diagnostics printed), not taken from the cache.
	src := t.TempDir()
	for _, name := range []string{"a.cc", "b.cc", "v.h"} {
		b, err := os.ReadFile(filepath.Join("testdata/unitesc", name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "b.cc" {
			b = fmt.Appendf(b, "int unique_%d() { return 0; }\n", time.Now().UnixNano())
		}
		if err := os.WriteFile(filepath.Join(src, name), b, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{filepath.Join(src, "a.cc"), filepath.Join(src, "b.cc")}
	bin := filepath.Join(t.TempDir(), "want")
	if out, err := exec.Command(gxx, append([]string{"-std=gnu++17", "-w", "-o", bin}, files...)...).CombinedOutput(); err != nil {
		t.Fatalf("g++: %v\n%s", err, out)
	}
	want, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	unitsModule(t, dir, files...)
	got := filepath.Join(t.TempDir(), "got")
	cmd := testenv.Command(t, testenv.GoToolPath(t), "build", "-gcflags=-m", "-o", got, ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	moved := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if _, v, ok := strings.Cut(line, "moved to heap: "); ok && strings.Contains(line, "b_cc_") {
			moved[v] = true
		}
	}
	for v, heap := range map[string]bool{"a": false, "b": true, "c": false} {
		if moved[v] != heap {
			t.Errorf("%s moved to heap: %v, want %v\n%s", v, moved[v], heap, out)
		}
	}
	if out, err := exec.Command(got).Output(); err != nil || string(out) != string(want) {
		t.Errorf("output %q (%v), want %q", out, err, want)
	}
}

// TestCxxUnits is TestCxx with each program translated as a unit.
func TestCxxUnits(t *testing.T) {
	gxx, err := exec.LookPath("g++")
	if err != nil {
		t.Skip("no g++")
	}
	testenv.MustHaveGoRun(t)
	if testing.Short() {
		t.Skip("each program is built a second time")
	}
	files, err := filepath.Glob("testdata/cxx/*.cc")
	if err != nil || len(files) == 0 {
		t.Fatalf("no tests: %v", err)
	}
	for _, f := range files {
		t.Run(strings.TrimSuffix(filepath.Base(f), ".cc"), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			unitsModule(t, dir, f)
			bin := filepath.Join(t.TempDir(), "want")
			if out, err := exec.Command(gxx, "-std=gnu++17", "-w", "-o", bin, f).CombinedOutput(); err != nil {
				t.Fatalf("g++: %v\n%s", err, out)
			}
			want, err := exec.Command(bin).Output()
			if err != nil {
				t.Fatal(err)
			}
			if got := goRun(t, dir); got != string(want) {
				t.Errorf("output differs from g++'s\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// TestUnitsDisagree checks that units whose declarations of a function
// or an object with external linkage do not agree are refused: each is
// compiled by itself, so nothing else would see that one of them passes
// an integer where the other takes a pointer.
func TestUnitsDisagree(t *testing.T) {
	const victim = "char victim[16];\n"
	for _, test := range []struct {
		name, a, b string
		ok         bool
	}{
		{"object", "extern long x;\nint main(void) { x = 1; return 0; }\n", "char *x;\n", false},
		{"parameter", "void set(long v);\nint main(void) { set(1); return 0; }\n", "void set(char *p) { *p = 88; }\n", false},
		{"result", "long *get(void);\nint main(void) { *get() = 1; return 0; }\n", victim + "long get(void) { return (long)victim; }\n", false},
		{"pointee", "void set(long *v);\nint main(void) { long v; set(&v); return 0; }\n", "void set(char **p) { **p = 88; }\n", false},
		{"member", "struct T { long a, b; };\nvoid put(struct T *t);\nint main(void) { struct T t = {0}; put(&t); return 0; }\n",
			"struct T { long a; char *b; };\nvoid put(struct T *t) { *t->b = 88; }\n", false},
		{"length", "extern char tab[4096];\nint main(void) { tab[4000] = 1; return 0; }\n", "char tab[8];\n", false},
		{"unsized", "extern int tab[];\nint main(void) { return tab[1]; }\n", "int tab[4];\n", true},
		{"opaque", "struct T;\nstruct T *get(void);\nvoid put(struct T *t);\nint main(void) { put(get()); return 0; }\n",
			"struct T { long a; char *b; } v;\nstruct T *get(void) { return &v; }\nvoid put(struct T *t) { t->a = 1; }\n", true},
		{"numbers", "struct T { unsigned a, b; };\nvoid put(struct T *t);\nint main(void) { struct T t = {0}; put(&t); return 0; }\n",
			"union U { unsigned u; int i; unsigned char c[4]; };\nstruct T { unsigned a; union U b; };\nvoid put(struct T *t) { t->b.i = 1; }\n", true},
		{"shorter", "struct T { unsigned a, b; };\nvoid put(struct T *t);\nint main(void) { struct T t = {0}; put(&t); return 0; }\n",
			"struct T { unsigned a, b, c; };\nvoid put(struct T *t) { t->c = 1; }\n", false},
		// An object that is declared as a struct of numbers shorter
		// than the one it is defined as, and not as a longer one.
		{"prefix", "struct H { unsigned a; };\nextern struct H obj;\nint main(void) { return obj.a != 1; }\n",
			"struct D { unsigned a, b, c; };\nstruct D obj = {1, 2, 3};\n", true},
		{"longer", "struct H { unsigned a, b, c, d; };\nextern struct H obj;\nint main(void) { return obj.d; }\n",
			"struct D { unsigned a; };\nstruct D obj = {1};\n", false},
		{"prefixptr", "struct H { unsigned long a; };\nextern struct H obj;\nint main(void) { obj.a = 1; return 0; }\n",
			"struct D { char *p; long n; };\nstruct D obj;\n", false},
		// A struct declared in a struct of C's, which C++ has as a
		// member class.
		{"nested.cc", "struct Outer { struct In { int a, b; } in; struct In2 { char *p; } in2; long n; };\nextern \"C\" void put(struct Outer *o);\nint main() { Outer o = {}; put(&o); return o.in.a != 1; }\n",
			"", true},
		// A class that one unit only declares, in C's part of a header.
		{"declared.cc", "extern \"C\" { struct T; }\nT *get();\nvoid put(T *t);\nint main() { put(get()); return 0; }\n",
			"struct T { long a; char *b; };\nT v;\nT *get() { return &v; }\nvoid put(T *t) { t->a = 1; }\n", true},
		// A struct that one unit declares before C's part of the
		// header that defines it.
		{"declfirst.cc", "struct T;\nextern \"C\" { struct T { long a; char *b; }; }\nT *get();\nvoid put(T *t);\nint main() { put(get()); return 0; }\n",
			"extern \"C\" { struct T { long a; char *b; }; }\nT v;\nT *get() { return &v; }\nvoid put(T *t) { t->a = 1; }\n", true},
		// A class that one unit only declares, and another defines in
		// C's part of a header.
		{"declonly.cc", "struct T;\nT *get();\nvoid put(T *t);\nint main() { put(get()); return 0; }\n",
			"extern \"C\" { struct T { long a; char *b; }; }\nT v;\nT *get() { return &v; }\nvoid put(T *t) { t->a = 1; }\n", true},
		// A function whose result is of a class with no name, which
		// each unit has its own of: one if they are laid out alike.
		{"unnamed.cc", "static const struct { long operator()(long v) const { return v + 1; } } inc;\ntemplate <class F> struct Wrap { F f; long n; };\nstruct S { auto get() const { return Wrap<decltype(inc)>{inc, 2}; } };\nlong use();\nint main() { S s; return s.get().n + use() != 4; }\n",
			"static const struct { long operator()(long v) const { return v + 1; } } inc;\ntemplate <class F> struct Wrap { F f; long n; };\nstruct S { auto get() const { return Wrap<decltype(inc)>{inc, 2}; } };\nlong use() { S s; return s.get().n; }\n", true},
		// An instance of a template with a class of an unnamed
		// namespace is the unit's own.
		{"anon.cc", "namespace { struct F { long k; long operator()(long v) const { return v * k; } }; }\ntemplate <class T> long apply(T f, long v) { return f(v); }\nlong other();\nint main() { return apply(F{2}, 3) + other() != 15; }\n",
			"namespace { struct F { long k; long operator()(long v) const { return v * k + 1; } }; }\ntemplate <class T> long apply(T f, long v) { return f(v); }\nlong other() { return apply(F{4}, 2); }\n", true},
		// C++: a class's virtual functions are the methods of one
		// interface of the package's.
		{"virtual.cc", "struct S { long n; virtual long f(long v) { return v; } };\nS *get();\nint main() { return get()->f(1) != 0; }\n",
			"struct S { long n; virtual long f(char *p) { *p = 88; return 0; } };\nS *get() { return new S; }\n", false},
		{"virtuals.cc", "struct S { long n; virtual long f(long v) { return v; } };\nS *get();\nint main() { return get()->f(1) != 1; }\n",
			"struct S { long n; virtual long f(long v) { return v; } };\nS *get() { return new S; }\n", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := t.TempDir()
			ext := ".c"
			if strings.HasSuffix(test.name, ".cc") {
				ext = ".cc"
			}
			a, b := filepath.Join(src, "a"+ext), filepath.Join(src, "b"+ext)
			if test.name == "nested.cc" {
				// (The other unit is C.)
				b = filepath.Join(src, "b.c")
				test.b = "struct Outer { struct In { int a, b; } in; struct In2 { char *p; } in2; long n; };\nvoid put(struct Outer *o) { o->in.a = 1; }\n"
			}
			if err := os.WriteFile(a, []byte(test.a), 0o666); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(b, []byte(test.b), 0o666); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := ccmain.Run([]string{"-units", t.TempDir(), "-main", a, b}, &stdout, &stderr)
			switch {
			case test.ok && code != 0:
				t.Errorf("refused:\n%s", stderr.String())
			case !test.ok && code == 0:
				t.Errorf("units that disagree were translated")
			case !test.ok && !strings.Contains(stderr.String(), "differently"):
				t.Errorf("refused for another reason:\n%s", stderr.String())
			}
		})
	}
}
