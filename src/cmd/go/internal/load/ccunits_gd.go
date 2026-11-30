// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package load

import (
	"errors"
	"fmt"
	"go/build"
	"io/fs"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"

	cchost "cmd/cc/host"
	"cmd/go/internal/fsys"
	"cmd/go/internal/str"
	"cmd/internal/quoted"
)

// C and C++ packages (gd fork; doc/gd/cc.md, "Packages of C and C++").
//
// A package whose Go files have //go:cc lines before their package
// clauses has C and C++ too, which cmd/cc translates and the compiler
// compiles one file at a time:
//
//	//go:cc files pattern...              the files
//	//go:cc files flag... -- pattern...   and the flags for those
//	//go:cc flags flag...                 flags for every file
//	//go:cc flags flag... -- pattern...   for the files that match
//	//go:cc extern name...                functions that the program's Go defines
//	//go:cc undef                         a call of any other undefined function panics
//
// The files that have the lines are chosen by build constraints as ever,
// and so what is built is.

// A CCPackage is the C and C++ of a package.
type CCPackage struct {
	Files  []cchost.PackageFile
	Extern []string
	Undef  bool
}

const ccDirective = "//go:cc"

// ccDirectives are the words of p's //go:cc lines, and where they are.
func ccDirectives(bp *build.Package) (lines [][]string, pos []string, err error) {
	if bp == nil {
		return nil, nil, nil
	}
	for _, d := range bp.Directives {
		rest, ok := strings.CutPrefix(d.Text, ccDirective)
		if !ok || rest != "" && rest[0] != ' ' && rest[0] != '\t' {
			continue
		}
		words, err := quoted.Split(strings.TrimSpace(rest))
		if err != nil {
			return nil, nil, &CCError{d.Pos.String(), err}
		}
		lines = append(lines, words)
		pos = append(pos, d.Pos.String())
	}
	return lines, pos, nil
}

// HasCC reports whether bp has //go:cc lines.
func HasCC(bp *build.Package) bool {
	lines, _, _ := ccDirectives(bp)
	return len(lines) > 0
}

// A CCError is an error in a //go:cc line.
type CCError struct {
	Pos string
	Err error
}

func (e *CCError) Error() string { return fmt.Sprintf("%s: //go:cc: %v", e.Pos, e.Err) }
func (e *CCError) Unwrap() error { return e.Err }

// ccPackage is the C and C++ that bp's //go:cc lines say, nil if it has
// none.
func ccPackage(bp *build.Package) (*CCPackage, error) {
	lines, pos, err := ccDirectives(bp)
	if err != nil || len(lines) == 0 {
		return nil, err
	}
	type group struct {
		flags    []string
		patterns []string
		pos      string
	}
	var files, flags []group
	cc := new(CCPackage)
	for i, words := range lines {
		fail := func(format string, args ...any) error {
			return &CCError{pos[i], fmt.Errorf(format, args...)}
		}
		if len(words) == 0 {
			return nil, fail("nothing follows")
		}
		verb, words := words[0], words[1:]
		switch verb {
		case "files", "flags":
			g := group{pos: pos[i]}
			switch j := slices.Index(words, "--"); {
			case j >= 0:
				g.flags, g.patterns = words[:j], words[j+1:]
			case verb == "files":
				g.patterns = words
			default:
				g.flags = words
			}
			if err := cchost.CheckFlags(g.flags); err != nil {
				return nil, fail("%v", err)
			}
			for _, pat := range g.patterns {
				if err := checkCCPattern(strings.TrimPrefix(pat, "!")); err != nil {
					return nil, fail("%v", err)
				}
			}
			if verb == "files" {
				if len(g.patterns) == 0 {
					return nil, fail("no files")
				}
				files = append(files, g)
			} else {
				flags = append(flags, g)
			}
		case "extern":
			if len(words) == 0 {
				return nil, fail("no names")
			}
			for _, name := range words {
				if _, err := pathpkg.Match(name, ""); err != nil {
					return nil, fail("%s: %v", name, err)
				}
			}
			cc.Extern = append(cc.Extern, words...)
		case "undef":
			if len(words) > 0 {
				return nil, fail("undef has no arguments")
			}
			cc.Undef = true
		default:
			return nil, fail("%s is not one of files, flags, extern and undef", verb)
		}
	}
	have := map[string]bool{}
	walk := &ccWalk{root: bp.Dir, dirs: map[string][]fs.DirEntry{}}
	for _, g := range files {
		var list []string
		for _, pat := range g.patterns {
			if not, ok := strings.CutPrefix(pat, "!"); ok {
				list = slices.DeleteFunc(list, func(name string) bool { return matchCC(not, name) })
				continue
			}
			names, err := walk.glob(pat)
			if err != nil {
				return nil, &CCError{g.pos, err}
			}
			if len(names) == 0 {
				return nil, &CCError{g.pos, fmt.Errorf("pattern %s: no matching files found", pat)}
			}
			list = append(list, names...)
		}
		for _, name := range list {
			switch pathpkg.Ext(name) {
			case ".c", ".cc", ".cpp", ".cxx", ".c++", ".C":
			default:
				return nil, &CCError{g.pos, fmt.Errorf("%s is not a C or C++ file", name)}
			}
			var fl []string
			for _, f := range flags {
				if len(f.patterns) == 0 {
					fl = append(fl, f.flags...)
				}
			}
			fl = append(fl, g.flags...)
			for _, f := range flags {
				on := false
				for _, pat := range f.patterns {
					if not, ok := strings.CutPrefix(pat, "!"); ok {
						on = on && !matchCC(not, name)
					} else {
						on = on || matchCC(pat, name)
					}
				}
				if on {
					fl = append(fl, f.flags...)
				}
			}
			if key := fmt.Sprintf("%q %q", name, fl); !have[key] {
				have[key] = true
				cc.Files = append(cc.Files, cchost.PackageFile{Name: name, Flags: fl})
			}
		}
	}
	// In the order of their names, whatever lines they are in: it is that
	// of C++'s constructors.
	slices.SortStableFunc(cc.Files, func(a, b cchost.PackageFile) int { return strings.Compare(a.Name, b.Name) })
	return cc, nil
}

// checkCCPattern reports what is wrong with the pattern: it is path.Match's
// of a file in the package's directory or below it, and an element **
// is any number of directories.
func checkCCPattern(pat string) error {
	if pat == "" || !fs.ValidPath(pat) || pat == "." {
		return fmt.Errorf("invalid pattern %q", pat)
	}
	for _, elem := range strings.Split(pat, "/") {
		if _, err := pathpkg.Match(elem, ""); err != nil || elem != "**" && strings.Contains(elem, "**") {
			return fmt.Errorf("invalid pattern %q", pat)
		}
	}
	return nil
}

// matchCC reports whether name matches the pattern.
func matchCC(pat, name string) bool {
	return matchElems(strings.Split(pat, "/"), strings.Split(name, "/"))
}

func matchElems(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			for i := range len(name) + 1 {
				if matchElems(pat[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, _ := pathpkg.Match(pat[0], name[0]); !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}

// A ccWalk finds files that are the package's: those that are in the
// module when it is packaged (resolveEmbed).
type ccWalk struct {
	root string
	dirs map[string][]fs.DirEntry
}

func (w *ccWalk) read(dir string) ([]fs.DirEntry, error) {
	if l, ok := w.dirs[dir]; ok {
		return l, nil
	}
	full := filepath.Join(w.root, filepath.FromSlash(dir))
	l, err := fsys.ReadDir(full)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if dir != "" && slices.ContainsFunc(l, func(e fs.DirEntry) bool { return e.Name() == "go.mod" && !e.IsDir() }) {
		l = nil // another module's
	}
	w.dirs[dir] = l
	return l, err
}

func (w *ccWalk) glob(pat string) (names []string, err error) {
	var walk func(dir string, elems []string) error
	walk = func(dir string, elems []string) error {
		entries, err := w.read(dir)
		if err != nil {
			return err
		}
		if elems[0] == "**" {
			if len(elems) > 1 {
				if err := walk(dir, elems[1:]); err != nil {
					return err
				}
			}
		}
		for _, e := range entries {
			name := e.Name()
			// (As the go command's patterns have it.)
			if name[0] == '.' || name[0] == '_' || isBadEmbedName(name) {
				continue
			}
			full := pathpkg.Join(dir, name)
			switch {
			case elems[0] == "**" && e.IsDir():
				if err := walk(full, elems); err != nil {
					return err
				}
			case elems[0] == "**":
				if len(elems) == 1 && e.Type().IsRegular() {
					names = append(names, full)
				}
			default:
				ok, _ := pathpkg.Match(elems[0], name)
				if !ok {
					break
				}
				if len(elems) > 1 && e.IsDir() {
					if err := walk(full, elems[1:]); err != nil {
						return err
					}
				} else if len(elems) == 1 && e.Type().IsRegular() {
					names = append(names, full)
				}
			}
		}
		return nil
	}
	err = walk("", strings.Split(pat, "/"))
	slices.Sort(names)
	return slices.Compact(names), err
}

// CCTree lists the files that a vendored copy of the package in dir
// needs, whose //go:cc lines name files of its tree: all of them but Go's,
// since which headers are included is not known.
func CCTree(dir string) (names []string, err error) {
	err = fsys.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		name := d.Name()
		if name[0] == '.' || name[0] == '_' || isBadEmbedName(name) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if _, err := fsys.Stat(filepath.Join(path, "go.mod")); err == nil {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && !strings.HasSuffix(name, ".go") {
			names = append(names, filepath.ToSlash(str.TrimFilePathPrefix(path, dir)))
		}
		return nil
	})
	return names, err
}
