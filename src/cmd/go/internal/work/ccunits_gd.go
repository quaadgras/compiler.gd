// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package work

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	cchost "cmd/cc/host"
	"cmd/go/internal/cache"
	"cmd/go/internal/cfg"
	"cmd/go/internal/fsys"
	"cmd/go/internal/load"
	"cmd/go/internal/lockedfile"
)

// The C and C++ of a package that has //go:cc lines (gd fork;
// load.CCPackage) are translated before anything says whether the
// package has to be compiled: which headers a file includes, only its
// translation says. A translation is kept, with the hashes of what it
// read, in a directory of the cache that is the package's, whatever its
// tags chose (a file with other flags is another there), so that one
// with nothing changed is only a look at those files; what it wrote is
// then an input of the compilation, as a source file is.

// ccTranslations are the translations of this go command: one for a
// package and its test's variants, which have the same C.
type ccTranslations struct {
	mu sync.Mutex
	m  map[string]*ccTranslation
}

type ccTranslation struct {
	once   sync.Once
	result *cchost.PackageResult
	err    error
}

// ccUnits translates p's C and C++.
func (b *Builder) ccUnits(p *load.Package) (*cchost.PackageResult, error) {
	if cfg.BuildN {
		return new(cchost.PackageResult), nil
	}
	c := cchost.PackageConfig{
		Dir:    p.Dir,
		Name:   p.Name,
		Main:   p.Name == "main" && !p.Internal.ForceLibrary && !hasGoMain(p),
		Undef:  p.Internal.CC.Undef,
		Extern: p.Internal.CC.Extern,
		Files:  p.Internal.CC.Files,
		Read:   fsys.ReadFile,
	}
	key, val, _ := cfg.GetArchEnv()
	path, _, _ := strings.Cut(p.ImportPath, " ") // not which test's
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s\n%s\n%s\n%s %s %s=%s\n", path, p.Name, p.Dir, cfg.Goos, cfg.Goarch, key, val))))[:32]

	b.ccTranslations.mu.Lock()
	if b.ccTranslations.m == nil {
		b.ccTranslations.m = map[string]*ccTranslation{}
	}
	memo := fmt.Sprint(sum, c.Main) // a package main's, and its test's
	t := b.ccTranslations.m[memo]
	if t == nil {
		t = new(ccTranslation)
		b.ccTranslations.m[memo] = t
	}
	b.ccTranslations.mu.Unlock()
	t.once.Do(func() {
		if isCrossBuild(nil) {
			t.err = fmt.Errorf("cmd/cc builds C for the GOOS and GOARCH of the environment, not of a go env file: set them in the environment")
			return
		}
		all, err := ccCacheDir()
		if err != nil {
			t.err = err
			return
		}
		c.Out = filepath.Join(all, sum)
		if t.err = os.MkdirAll(c.Out, 0o777); t.err != nil {
			return
		}
		// One go command at a time.
		unlock, err := lockedfile.MutexAt(filepath.Join(c.Out, "lock")).Lock()
		if err != nil {
			t.err = err
			return
		}
		defer unlock()
		start := time.Now()
		t.result, t.err = cchost.PackageUnits(c)
		if t.err == nil && (cfg.BuildX || cfg.BuildV) {
			b.BackgroundShell().Printf("# %s: go tool cc: %d of %d files translated, %.1fs\n", p.ImportPath, t.result.Translated, len(c.Files), time.Since(start).Seconds())
		}
		now := time.Now()
		os.Chtimes(filepath.Join(c.Out, "lock"), now, now) // used: trimCC keeps it
		trimCC(all, sum)
	})
	return t.result, t.err
}

// ccCacheDir is where translations are kept.
func ccCacheDir() (string, error) {
	dir, _, err := cache.DefaultDir()
	if err != nil || dir == "off" || dir == "" {
		return "", fmt.Errorf("the C and C++ of packages (//go:cc) is translated to the build cache, and there is none")
	}
	return filepath.Join(dir, "gd-cc"), nil
}

// trimCC removes the translations that nothing used for five days, as the
// build cache does.
func trimCC(all, keep string) {
	entries, _ := os.ReadDir(all)
	for _, e := range entries {
		if e.Name() == keep || !e.IsDir() {
			continue
		}
		dir := filepath.Join(all, e.Name())
		if st, err := os.Stat(filepath.Join(dir, "lock")); err == nil && time.Since(st.ModTime()) > 5*24*time.Hour {
			os.RemoveAll(dir)
		}
	}
}

// hasGoMain reports whether p's Go has a main function.
func hasGoMain(p *load.Package) bool {
	for _, name := range p.GoFiles {
		if !filepath.IsAbs(name) {
			name = filepath.Join(p.Dir, name)
		}
		src, err := fsys.ReadFile(name)
		if err != nil {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			continue // the compiler's to report
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "main" {
				return true
			}
		}
	}
	return false
}

// ccRoot copies the root of the translation to the object directory, where
// what the go command generates is, and returns its name there.
func (b *Builder) ccRoot(a *Action, r *cchost.PackageResult) (string, error) {
	root := filepath.Join(a.Objdir, "cc_root.go")
	if cfg.BuildN {
		return root, nil
	}
	return root, os.WriteFile(root, r.Root, 0o666)
}

// ccError is err, of a translation, with the files in it named from the
// package's directory.
func ccError(p *load.Package, err error) error {
	return fmt.Errorf("%s: %s", p.ImportPath, strings.ReplaceAll(err.Error(), p.Dir+string(filepath.Separator), ""))
}
