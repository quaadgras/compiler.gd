// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"fmt"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
)

// The units of a Go package that the go command builds from C and C++
// (//go:cc; doc/gd/cc.md).

// A PackageConfig is a package to translate.
type PackageConfig struct {
	Dir    string        // the package's directory, which names are relative to
	Name   string        // the package's name
	Main   bool          // C's main, if there is one, is the program's
	Undef  bool          // a call of a function that nothing defines panics when it runs, unless Extern has it
	Extern []string      // patterns of the functions that the program's Go defines
	Files  []PackageFile // what to translate
	Read   ReadFile      // reads the sources
	Out    string        // the directory to write to, which other configurations of the package may have too
}

// A PackageFile is a C or C++ file of a package, and the flags that it
// is translated with: -D, -U, -I and -include, as a C compiler has them.
// The same file may be there more than once, with other flags.
type PackageFile struct {
	Name  string // with slashes, relative to the directory
	Flags []string
}

// A PackageResult is what PackageUnits wrote.
type PackageResult struct {
	Root       []byte   // the Go that is compiled with the package's own
	Units      []string // those that Go compiles one by one
	Translated int      // how many of them were not there
	Sum        string   // says what the Go is
}

// PackageUnits translates the files of a package to units, and those
// only that changed.
func PackageUnits(c PackageConfig) (*PackageResult, error) {
	// (The go command's limit, which what it does next is under.)
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(-1))
	limitMemory()
	var files []unitFile
	for _, f := range c.Files {
		uf := unitFile{
			path: filepath.Join(c.Dir, filepath.FromSlash(f.Name)),
			name: f.Name,
			tag:  goIdent(strings.NewReplacer("/", "_", ".", "_").Replace(f.Name)) + "_" + hash8(f.Name + "\x00" + strings.Join(f.Flags, "\x00"))[:6],
		}
		var err error
		if uf.incDirs, uf.pre, err = CheckFlags(c.Dir, f.Flags); err != nil {
			return nil, err
		}
		files = append(files, uf)
	}
	o := options{pkg: c.Name, main: c.Main, undef: c.Undef, link: true, read: c.Read}
	if len(c.Extern) > 0 {
		o.extern = func(name string) bool {
			return slices.ContainsFunc(c.Extern, func(pat string) bool {
				ok, _ := path.Match(pat, name)
				return ok
			})
		}
	}
	n, infos, err := translateUnitFiles(files, o, c.Out, c.Dir)
	if err != nil {
		return nil, err
	}
	root, err := unitRoot(infos, o)
	if err != nil {
		return nil, err
	}
	r := &PackageResult{Root: root, Translated: n}
	var sums strings.Builder
	sums.WriteString(hash16(root))
	for _, in := range infos {
		r.Units = append(r.Units, filepath.Join(c.Out, in.Tag+".go"))
		fmt.Fprintf(&sums, " %s %s", in.Tag, in.Sum)
	}
	r.Sum = hash16([]byte(sums.String()))
	return r, nil
}

// CheckFlags returns what flags mean to a file of the package in dir:
// the directories to search, and what is read before the file.
func CheckFlags(dir string, flags []string) (incDirs []string, pre string, err error) {
	var b strings.Builder
	for i := 0; i < len(flags); i++ {
		f := flags[i]
		arg := func(prefix string) (string, error) {
			if v := strings.TrimPrefix(f, prefix); v != "" {
				return v, nil
			}
			if i+1 == len(flags) {
				return "", fmt.Errorf("flag %s has no argument", f)
			}
			i++
			return flags[i], nil
		}
		local := func(name string) error {
			if !filepath.IsLocal(filepath.FromSlash(name)) {
				return fmt.Errorf("flag %s: %s is not in the package's directory", f, name)
			}
			return nil
		}
		switch {
		case f == "-include":
			name, err := arg("-include")
			if err != nil {
				return nil, "", err
			}
			if err := local(name); err != nil {
				return nil, "", err
			}
			fmt.Fprintf(&b, "#include \"%s\"\n", name)
		case strings.HasPrefix(f, "-D"):
			v, err := arg("-D")
			if err != nil {
				return nil, "", err
			}
			name, val, ok := strings.Cut(v, "=")
			if !ok {
				val = "1"
			}
			macro, _, _ := strings.Cut(name, "(")
			if !isCIdent(macro) || strings.ContainsAny(v, "\r\n") {
				return nil, "", fmt.Errorf("flag -D%s defines no macro", v)
			}
			fmt.Fprintf(&b, "#undef %s\n#define %s %s\n", macro, name, val)
		case strings.HasPrefix(f, "-U"):
			v, err := arg("-U")
			if err != nil {
				return nil, "", err
			}
			if !isCIdent(v) {
				return nil, "", fmt.Errorf("flag -U%s undefines no macro", v)
			}
			fmt.Fprintf(&b, "#undef %s\n", v)
		case strings.HasPrefix(f, "-I"):
			v, err := arg("-I")
			if err != nil {
				return nil, "", err
			}
			if err := local(v); err != nil {
				return nil, "", err
			}
			incDirs = append(incDirs, filepath.Join(dir, filepath.FromSlash(v)))
		default:
			return nil, "", fmt.Errorf("flag %s is not one of -D, -U, -I and -include", f)
		}
	}
	return incDirs, b.String(), nil
}

func isCIdent(s string) bool {
	for i, r := range s {
		if !(r == '_' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || i > 0 && '0' <= r && r <= '9') {
			return false
		}
	}
	return s != ""
}
