// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Units (cc -units dir; doc/gd/cc.md).
//
// Each C file is translated to a Go file of its own, which cmd/compile
// compiles by itself (a file that begins with //go:unit), as a C
// compiler compiles the C file: so that a change to one C file
// translates and compiles that one, and the rest is taken from where it
// was kept. The Go of a unit is made of that unit alone:
//
//   - It declares every type it uses. A type has the same name in every
//     unit, made of what names it in C (a class's mangled name) or of
//     its layout, and the compiler makes the units' types of one name
//     one type. A class that the unit only has declared is a type with
//     no size, declared so (c23.Incomplete): the unit that defines the
//     class gives the type.
//   - A function with external linkage that it defines has its C name,
//     and one that it only calls is declared without a body. An inline
//     function, or a template's, is defined by every unit that uses it
//     and marked //go:dupok: each unit inlines its own, and the linker
//     keeps one.
//   - An object with external linkage is declared by every unit that
//     names it, and is one object: the unit that defines it gives it
//     its value. An object that several units define (an inline
//     variable, a template's static member, a table of virtual
//     functions, a static local of an inline function) is given its
//     constants by each, and is initialized by code once.
//   - What has internal linkage has the unit's tag in its name.
//   - Nothing is initialized by Go: a unit has two functions, one that
//     makes its objects and gives them their constants (cc_initA_tag)
//     and one that runs its initializers (cc_initB_tag). The root, the
//     one file of the package that is compiled as Go is, calls every
//     unit's first function, then every unit's second, then main.
//
// A unit's Go is kept with the list of what its translation read: it
// is translated again only if one of those files changed.

const unitMarker = "//go:unit\n"

// unitInfo is what a unit's translation tells the root, kept beside
// its Go (tag.ccu).
type unitInfo struct {
	Tag        string
	File       string
	Options    string            // the translation's options: another's Go is not this one's
	Imports    []string          // the packages its Go imports
	Defs       []string          // the functions with external linkage that it defines
	Undefs     map[string]string // those it calls and does not define: the Go name, and C's
	Opaques    []string          // the types it has only declared
	Types      map[string]string // the classes it defines: the Go type, and its layout
	Sigs       map[string]string // its functions and objects with external linkage: the Go name, and its type (unitSig)
	Recs       map[string]string // the structs and unions of C's that those types name, and their members
	Views      []string          // the unions that are views in it (view.go)
	ViewValues []string          // those that could be, and that it has objects of
	Main       bool              // it has main
	Sum        string            // the hash of its Go
	Inputs     map[string]string // what the translation read, and its hash ("" for a file that was not there)
}

func (in *unitInfo) def(name string, dupok bool) {
	in.Defs = append(in.Defs, name)
}

func (in *unitInfo) undef(goName, cName string) {
	if in.Undefs == nil {
		in.Undefs = map[string]string{}
	}
	in.Undefs[goName] = cName
}

// sig records the Go type that the unit gives to a function or an
// object with external linkage, which every unit must give it alike:
// nothing else checks what one unit passes to another.
func (in *unitInfo) sig(goName, goType string) {
	if in.Sigs == nil {
		in.Sigs = map[string]string{}
	}
	in.Sigs[goName] = goType
}

func (in *unitInfo) setImports(used map[string]bool, libc map[string]bool) {
	if used["c23"] {
		in.Imports = append(in.Imports, "internal/c23")
	}
	for path := range libc {
		if used[libcAlias(path)] {
			in.Imports = append(in.Imports, "internal/c23/"+path)
		}
	}
	sort.Strings(in.Imports)
}

// unitPre is what a unit's own names begin with after their kind: its
// tag. "" if the Go is not a unit's.
func (pg *pkgGen) unitPre() string {
	if pg.o.unit == "" {
		return ""
	}
	return pg.o.unit + "_"
}

// hash16 says which content b is.
func hash16(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

// firstErrors are the first few of errs that are errors: those of other
// files than the first that has one are as useful.
func firstErrors(errs []error) (list []error) {
	for _, err := range errs {
		if err != nil && len(list) < 10 {
			list = append(list, err)
		}
	}
	return list
}

func hash8(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:4])
}

// sharedStatic reports whether s is a static local of a function with
// external linkage (or its guard): the object of every unit that has
// the function, which an inline function's are.
func sharedStatic(s *symbol) bool {
	return s.staticIn != nil && s.staticIn.kind == symFunc && s.staticIn.linkage == 'e' && !strings.Contains(s.staticIn.name, "._")
}

// staticName is the name of such an object: its function's, and which
// of the function's statics it is.
func staticName(s *symbol) string {
	fn := goIdent(s.staticIn.name)
	if s.staticN < 0 {
		return fmt.Sprintf("%s__guard_%d", fn, -1-s.staticN)
	}
	name, _, _ := strings.Cut(s.name, ".")
	return fmt.Sprintf("%s__%s_%d", fn, goIdent(name), s.staticN)
}

// sharedVar reports whether several units may define the object s.
func sharedVar(s *symbol) bool {
	return s.kind == symVar && (s.comdat && s.linkage == 'e' && !unitMangled(s.name) || sharedStatic(s))
}

// unitOwn reports whether a C++ class named by key (completeKey) is the
// unit's own, whatever another unit calls the same: a class of an
// unnamed namespace, or one with no name.
func unitOwn(t *ctype, key string) bool {
	if strings.Contains(key, "._") || strings.Contains(key, "_GLOBAL__N_1") {
		return true
	}
	return false
}

// unitTypeName is the Go name of a class in every unit, from what
// names it in all of them.
func (pg *pkgGen) unitTypeName(t *ctype, kw, tag, key string) string {
	if unitOwn(t, key) {
		key += "|" + pg.o.unit
	}
	return fmt.Sprintf("%s%s_%s_%s", pg.o.prefix, kw, goIdent(tag), hash8(key))
}

// unitRecordName is the Go name of the complete struct or union t in a
// unit: layout is its layout's key (record).
func (g *gen) unitRecordName(t *ctype, kw, tag, layout string) string {
	if t.rec.cdecl {
		// C's: two units' types of one tag are the same type if they
		// are laid out alike (a header of another version, or of a
		// library configured otherwise, gives another type), whether
		// the units are C or C++. The name is of the tag and of where
		// the members are.
		var shape strings.Builder
		fmt.Fprintf(&shape, "%s|%d|%d", tag, t.rec.size, t.rec.align)
		for _, f := range t.rec.fields {
			fmt.Fprintf(&shape, "|%d:%d:%v", f.off, f.t.sizeof(), f.t.isPtr())
			// What its pointers point to: a unit's my_main_controller,
			// whose buffer is uint8_t **[10] in libjpeg-turbo's 8-bit
			// copy and int16_t **[10] in its 12-bit one, is another
			// type, whose pointers are typed otherwise.
			ft := f.t
			for ft.kind == kArray && ft.elem != nil {
				shape.WriteString("[]")
				ft = ft.elem
			}
			if ft.isPtr() {
				shape.WriteString(ptrShape(ft.elem, 0))
			}
		}
		name := fmt.Sprintf("%s%s_%s_%s", g.o.prefix, kw, goIdent(tag), hash8(shape.String()))
		if t.rec.tag == "" && t.rec.tdName == "" || g.mirrorTaken(name) {
			// A type that nothing names (one that a typedef names is
			// the same in every unit: png_image), or one that another
			// of this unit is laid out as: named by its members too.
			name = fmt.Sprintf("%s%s_%s_%s", g.o.prefix, kw, goIdent(tag), hash8(layout))
		}
		return name
	}
	if k := completeKey(t); strings.HasPrefix(k, "c++:") {
		name := g.unitTypeName(t, kw, tag, k)
		if g.info.Types == nil {
			g.info.Types = map[string]string{}
		}
		// What two units' definitions of the class must agree on: its
		// size and where its members are. (Not the layout's key, in
		// which a member of unnamed type has the number that its
		// unit gave it; nor the members' names, which a library's
		// header may give otherwise to the library's own files, as
		// mbedtls's MBEDTLS_PRIVATE does.)
		var shape strings.Builder
		fmt.Fprintf(&shape, "%d|%d", t.rec.size, t.rec.align)
		for _, f := range t.rec.fields {
			fmt.Fprintf(&shape, "|%d:%d", f.off, f.t.sizeof())
		}
		g.info.Types[name] = hash8(shape.String())
		return name
	}
	return fmt.Sprintf("%s%s_%s_%s", g.o.prefix, kw, goIdent(tag), hash8(layout))
}

// ptrShape describes t, what a pointer member points to, for the name of
// a C struct across units: pointers, then the scalar or the tag that they
// end in, as far as a few levels.
func ptrShape(t *ctype, depth int) string {
	switch {
	case t == nil || depth > 4:
		return "?"
	case t.isPtr():
		return "*" + ptrShape(t.elem, depth+1)
	case t.kind == kArray:
		return "[]" + ptrShape(t.elem, depth+1)
	case t.kind == kStruct && t.rec != nil:
		return "s:" + t.rec.tag
	case t.kind == kVoid:
		return "v"
	case t.kind == kFunc:
		return "f"
	case t.isFloat():
		return fmt.Sprintf("f%d", t.sizeof())
	case t.isInteger():
		if t.isUnsigned() {
			return fmt.Sprintf("u%d", t.sizeof())
		}
		return fmt.Sprintf("i%d", t.sizeof())
	}
	return fmt.Sprintf("k%d", t.kind)
}

// opaque is the Go type of the class t, which the unit has only
// declared: "" if the Go is not a unit's, or nothing names the type in
// every unit (C's, whose tags are each file's).
func (g *gen) opaque(t *ctype) string {
	if g.o.unit == "" {
		return ""
	}
	k := completeKey(t)
	if !strings.HasPrefix(k, "c++:") || t.rec.cdecl {
		return "" // (C's: no name says which type it is before it is defined)
	}
	kw := "struct"
	if t.rec.union {
		kw = "union"
	}
	name := g.unitTypeName(t, kw, t.rec.tag, k)
	for _, o := range g.info.Opaques {
		if o == name {
			return name
		}
	}
	g.info.Opaques = append(g.info.Opaques, name)
	fmt.Fprintf(&g.types, "// %s is C's %s %s, which this file has only declared.\ntype %s struct{ _ c23.Incomplete }\n\n", name, kw, t.rec.tag, name)
	return name
}

// unitInits writes the unit's two functions.
func (pg *pkgGen) unitInits(b *strings.Builder) {
	writeInits(b, "cc_initA_"+pg.o.unit, pg.prelude.String()+pg.descInit.String()+pg.inits.String())
	writeInits(b, "cc_initB_"+pg.o.unit, pg.dynInits.String())
}

// unitMain writes cc_main, which calls C's main, in the unit that has
// it.
func (pg *pkgGen) unitMain(b *strings.Builder, u *unit) {
	m := pg.ext["main"]
	if !pg.o.main && !pg.o.link || m == nil || m.kind != symFunc || !m.defined {
		return
	}
	pg.info.Main = true
	b.WriteString(pg.mainFunc("cc_main", m, u))
}

// mainFunc is the Go function name that calls C's main, m, and exits
// with what it returns.
func (pg *pkgGen) mainFunc(name string, m *symbol, u *unit) string {
	args := ""
	if len(m.t.fn.params) >= 2 {
		g := &gen{pkgGen: pg, u: u}
		args = "int32(len(os.Args)), " + g.retype("c23.Args()", voidPtr, g.gt(m.t.fn.params[1]))
	}
	ret := fmt.Sprintf("%s(%s)", pg.names[m], args)
	// C's streams are flushed if main panics (a fault): what it
	// printed before is not lost. c23.Exit flushes them, and ends in
	// os.Exit, which runs no deferred call: this one runs only then.
	const flush = "\n\tdefer c23.Fflush(nil) // if main panics"
	if m.t.fn.ret.kind == kVoid {
		return fmt.Sprintf("\nfunc %s() {%s\n\t%s\n\tc23.Exit(0)\n}\n", name, flush, ret)
	}
	return fmt.Sprintf("\nfunc %s() {%s\n\tc23.Exit(int32(%s))\n}\n", name, flush, ret)
}

// unitTag is the tag of the unit that is the translation of file: what
// its Go file is called, and what its own names have in them.
func unitTag(file string) string {
	abs, err := filepath.Abs(file)
	if err != nil {
		abs = file
	}
	base := filepath.Base(file)
	return goIdent(strings.ReplaceAll(base, ".", "_")) + "_" + hash8(abs)[:6]
}

// fileHashes are the hashes of the files that units' translations
// read, each computed once.
type fileHashes struct {
	mu   sync.Mutex
	m    map[string]string
	read ReadFile
}

func (h *fileHashes) of(path string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s, ok := h.m[path]; ok {
		return s
	}
	s := ""
	if b, err := h.read(path); err == nil {
		sum := sha256.Sum256(b)
		s = hex.EncodeToString(sum[:])
	}
	h.m[path] = s
	return s
}

// ccKey says which cc this is: another's translation is not kept.
var ccKey = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return "?"
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		return "?"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
})

// A unitFile is a file to translate to a unit.
type unitFile struct {
	path    string   // what it is read as
	name    string   // what it is called: path, or relative to the package
	tag     string   // its unit's
	incDirs []string // searched for #include
	pre     string   // what is read before it: the flags' macros and files
}

// translateUnits translates each of files to a unit in dir, or keeps
// the unit that is there if nothing its translation read has changed,
// and writes the root. It reports how many it translated.
func translateUnits(files []string, o options, incDirs []string, dir string) (translated int, err error) {
	ufs := make([]unitFile, len(files))
	for i, f := range files {
		ufs[i] = unitFile{path: f, name: f, tag: unitTag(f), incDirs: incDirs}
	}
	translated, _, err = translateUnitFiles(ufs, o, dir, "")
	return translated, err
}

// translateUnitFiles is translateUnits. The names in what it writes are
// relative to the directory root, if that is not "".
func translateUnitFiles(files []unitFile, o options, dir, root string) (translated int, infos []*unitInfo, err error) {
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return 0, nil, err
	}
	key := ccKey()
	infos = make([]*unitInfo, len(files))
	errs := make([]error, len(files))
	read := o.read
	if read == nil {
		read = os.ReadFile
	}
	hashes := &fileHashes{m: map[string]string{}, read: read}
	var count atomic.Int64
	one := func(i int) {
		f, tag := files[i].path, files[i].tag
		opts := fmt.Sprintf("%v|%s|%s|%v|%v|%v|%q|%s|%s|%x", keepArenas(), o.pkg, o.prefix, o.debug, o.noViews, o.main && !o.link, files[i].incDirs, root, key, sha256.Sum256([]byte(files[i].pre+predefinedMacros())))
		goFile, infoFile := filepath.Join(dir, tag+".go"), filepath.Join(dir, tag+".ccu")
		if old := readUnitInfo(infoFile); old != nil && old.Options == opts && old.File == files[i].name {
			fresh := true
			for path, sum := range old.Inputs {
				if hashes.of(path) != sum {
					fresh = false
					break
				}
			}
			if _, err := os.Stat(goFile); err != nil {
				fresh = false
			}
			if fresh {
				if st, err := os.Stat(infoFile); o.link && err == nil && time.Since(st.ModTime()) > time.Hour {
					now := time.Now()
					os.Chtimes(infoFile, now, now) // used
				}
				infos[i] = old
				return
			}
		}
		in := newInputs()
		in.root, in.read = root, read
		b, err := in.readFile(f)
		if err != nil {
			errs[i] = err
			return
		}
		srcs := []source{{f, string(b)}}
		if files[i].pre != "" {
			srcs = []source{{filepath.Join(root, "<command-line>"), files[i].pre}, {f, string(b)}}
		}
		toks, err := lexUnitIn(srcs, files[i].incDirs, in)
		if err != nil {
			errs[i] = err
			return
		}
		u, err := parse(f, toks, o.noViews)
		if err != nil {
			errs[i] = err
			return
		}
		uo := o
		uo.unit = tag
		src, pg, err := generate(files[i].name, []*unit{u}, uo)
		if err != nil {
			if src != nil {
				os.WriteFile(goFile, src, 0o666) // to look at
			}
			errs[i] = err
			return
		}
		// (A copy: the unit's trees, which the generator has, are
		// not kept with it.)
		info := new(unitInfo)
		*info = pg.info
		info.Views, info.ViewValues = u.viewsUsed(), slices.Sorted(maps.Keys(u.viewValues))
		info.Tag, info.File, info.Options = tag, files[i].name, opts
		info.Sum = hash16(src)
		info.Inputs = map[string]string{}
		for path, sum := range in.files {
			info.Inputs[path] = hex.EncodeToString(sum[:])
		}
		for path := range in.missing {
			info.Inputs[path] = ""
		}
		data, _ := json.Marshal(info)
		if err := writeRename(goFile, src); err != nil {
			errs[i] = err
			return
		}
		if err := writeRename(infoFile, data); err != nil {
			errs[i] = err
			return
		}
		infos[i] = info
		count.Add(1)
	}
	// As many at a time as there are processors, and as the memory
	// that is free has room for: a unit's trees are a gigabyte or two
	// for a file that includes much (an editor's of Godot).
	// GOMEMLIMIT, if set, is the budget instead of the free memory: at a
	// gigabyte a unit, which is about what they take with the GC's
	// headroom, and the GC kept to it.
	n := min(runtime.GOMAXPROCS(0), len(files))
	if lim := debug.SetMemoryLimit(-1); lim != math.MaxInt64 {
		n = max(1, min(n, int(lim>>30)))
	} else if avail := memAvailable(); avail > 0 {
		n = max(1, min(n, int(avail/(2<<30))))
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(files) {
					return
				}
				one(i)
			}
		}()
	}
	wg.Wait()
	if err := errors.Join(firstErrors(errs)...); err != nil {
		return int(count.Load()), nil, err
	}
	if vals := viewsDisagree(infos); vals != nil {
		maps.Copy(vals, o.noViews)
		o.noViews = vals
		return translateUnitFiles(files, o, dir, root)
	}
	// The units of files that are no longer the program's: at once, or,
	// if the directory is several programs' (a package's, with other
	// tags), when nothing used them for five days.
	have := map[string]bool{}
	for _, in := range infos {
		have[in.Tag] = true
	}
	if old, err := filepath.Glob(filepath.Join(dir, "*.ccu")); err == nil {
		for _, name := range old {
			if tag := strings.TrimSuffix(filepath.Base(name), ".ccu"); !have[tag] {
				if st, err := os.Stat(name); o.link && err == nil && time.Since(st.ModTime()) < 5*24*time.Hour {
					continue
				}
				os.Remove(name)
				os.Remove(filepath.Join(dir, tag+".go"))
			}
		}
	}
	if o.link {
		return int(count.Load()), infos, nil // PackageUnits writes it
	}
	rootGo, err := unitRoot(infos, o)
	if err != nil {
		return int(count.Load()), nil, err
	}
	rootFile := filepath.Join(dir, "cc_root.go")
	if old, err := os.ReadFile(rootFile); err != nil || string(old) != string(rootGo) {
		if err := writeRename(rootFile, rootGo); err != nil {
			return int(count.Load()), nil, err
		}
	}
	return int(count.Load()), infos, nil
}

func readUnitInfo(name string) *unitInfo {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil
	}
	in := new(unitInfo)
	if json.Unmarshal(data, in) != nil {
		return nil
	}
	return in
}

// cNameOf is C's name of the Go name of a function or an object, for
// an error.
func cNameOf(goName string, o options) string {
	n := strings.TrimPrefix(goName, o.prefix)
	for _, kind := range []string{"c_", "g_"} {
		if rest, ok := strings.CutPrefix(n, kind); ok {
			return rest
		}
	}
	return n
}

// unitRoot is the Go of the root of the units: the file of the package
// that is compiled as Go is, which has what no unit can have alone.
func unitRoot(infos []*unitInfo, o options) ([]byte, error) {
	imports := map[string]bool{"internal/c23": true}
	defs := map[string]string{}
	types := map[string]string{}
	typeIn := map[string]string{}
	opaque := map[string]bool{}
	undef := map[string]string{}
	undefIn := map[string]string{}
	main := ""
	if err := unitsAgree(infos, o); err != nil {
		return nil, err
	}
	for _, in := range infos {
		for _, p := range in.Imports {
			imports[p] = true
		}
		for _, d := range in.Defs {
			defs[d] = in.File
		}
		for name, layout := range in.Types {
			if old, ok := types[name]; ok && old != layout {
				return nil, fmt.Errorf("%s and %s define a class of one name differently (Go type %s): one of them must be in an unnamed namespace", typeIn[name], in.File, name)
			}
			types[name], typeIn[name] = layout, in.File
		}
		if in.Main {
			if main != "" {
				return nil, fmt.Errorf("%s and %s both define main", main, in.File)
			}
			main = in.File
		}
	}
	for _, in := range infos {
		for _, name := range in.Opaques {
			if _, ok := types[name]; !ok {
				opaque[name] = true
			}
		}
		for goName, cName := range in.Undefs {
			if _, ok := defs[goName]; !ok && !(o.link && (!o.undef || o.extern != nil && o.extern(cName))) {
				undef[goName], undefIn[goName] = cName, in.File
			}
		}
	}
	if o.main && main == "" && o.link {
		o.main = false // the package's Go has it
	}
	if o.main && main == "" {
		return nil, fmt.Errorf("no main function")
	}
	if len(undef) > 0 && !o.undef {
		var list []string
		for _, name := range sorted(undef) {
			list = append(list, fmt.Sprintf("\n\t%s: undefined reference to %q", undefIn[name], undef[name]))
		}
		if len(list) > 20 {
			list = append(list[:20], fmt.Sprintf("\n\t... and %d more", len(list)-20))
		}
		return nil, fmt.Errorf("undefined functions:%s", strings.Join(list, ""))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// Code generated by cmd/cc from the units of this directory, as their root. DO NOT EDIT.\n\npackage %s\n\nimport (\n", o.pkg)
	for _, p := range sorted(imports) {
		if p == "internal/c23" {
			fmt.Fprintf(&b, "\t%q\n", p)
		} else {
			fmt.Fprintf(&b, "\t_ %q\n", p)
		}
	}
	b.WriteString(")\n\n// The units' functions that make their objects, and that initialize them.\n")
	for _, in := range infos {
		fmt.Fprintf(&b, "func cc_initA_%s()\nfunc cc_initB_%s()\n", in.Tag, in.Tag)
	}
	if len(opaque) > 0 {
		b.WriteString("\n// The classes that no unit defines.\n")
		for _, name := range sorted(opaque) {
			fmt.Fprintf(&b, "type %s struct{ _ c23.Incomplete }\n", name)
		}
		b.WriteString("\nvar cc_opaque = [...]any{\n")
		for _, name := range sorted(opaque) {
			fmt.Fprintf(&b, "\t(*%s)(nil),\n", name)
		}
		b.WriteString("}\n")
	}
	if len(undef) > 0 {
		b.WriteString("\n// The functions that no unit defines (cc -undef).\n")
		for _, name := range sorted(undef) {
			fmt.Fprintf(&b, "func %s() { panic(%q) }\n", name, "cc: call of the undefined function "+undef[name])
		}
	}
	b.WriteString("\n// cc_init makes every unit's objects, then runs every unit's initializers.\nfunc cc_init() {\n\t_ = c23.Incomplete{}\n")
	if len(opaque) > 0 {
		b.WriteString("\t_ = cc_opaque\n")
	}
	for _, in := range infos {
		fmt.Fprintf(&b, "\tcc_initA_%s()\n", in.Tag)
	}
	for _, in := range infos {
		fmt.Fprintf(&b, "\tcc_initB_%s()\n", in.Tag)
	}
	b.WriteString("}\n")
	if o.main {
		b.WriteString("\nfunc cc_main()\n\nfunc main() {\n\tcc_init()\n\tcc_main()\n}\n")
	} else {
		b.WriteString("\nfunc init() { cc_init() }\n")
	}
	return []byte(b.String()), nil
}

// What the units of a package must agree on. Each is compiled by
// itself, with its own declarations of what the others define, and the
// linker joins them by name: so a unit that declared another's char *
// as a long, or its struct with other members, would pass what it likes
// for a pointer, and nothing would look. The root looks: every unit
// says the type it gives to each function and object with external
// linkage (unitSig), and the members of the structs and unions of C's
// that those types name (C's are each unit's own: a tag does not say
// which type it is), and two units that name the same thing must say
// the same. A type that one of them has only declared is the other's:
// what it points to is used by the one that knows what it is.

// unitSig is the type t of the function or object s, as every unit that
// declares it must have it.
func (g *gen) unitSig(s *symbol, t *ctype) string {
	return g.sigType(t, !strings.HasPrefix(s.name, "_Z"))
}

// sigType describes t by what its values are in memory and by the
// names of what its pointers point to. cabi: the name it is for is not
// mangled, so a class of C++'s in it may be a unit of C's struct.
func (g *gen) sigType(t *ctype, cabi bool) string {
	switch {
	case t == nil:
		return "?"
	case t.isPtr():
		if t.elem != nil && t.elem.kind == kVoid {
			return "*void"
		}
		if t.elem != nil && t.elem.kind == kFunc {
			// A descriptor, which says what it is of when it is
			// called (c23.FuncOf): units need not agree on it, and
			// Godot's do not, on EGL's functions whose pixmap is an
			// integer to X11 and a pointer to Wayland.
			return "*func"
		}
		return "*" + g.sigType(t.elem, cabi)
	case t.kind == kArray:
		if t.n < 0 {
			return "[?]" + g.sigType(t.elem, cabi)
		}
		return fmt.Sprintf("[%d]%s", t.n, g.sigType(t.elem, cabi))
	case t.kind == kStruct && t.rec != nil:
		return g.sigRecord(t, cabi)
	case t.kind == kFunc && t.fn != nil:
		var b strings.Builder
		b.WriteString("func(")
		for i, p := range t.fn.params {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(g.sigType(p, cabi))
		}
		if t.fn.variadic {
			b.WriteString(", ...")
		}
		if !t.fn.proto && len(t.fn.params) == 0 {
			b.WriteString("?")
		}
		b.WriteString(") ")
		b.WriteString(g.sigType(t.fn.ret, cabi))
		return b.String()
	case t.kind == kVoid:
		return "void"
	case t.kind == kBool:
		return "bool"
	case t.kind == kIntCap || t.kind == kUIntCap:
		return "intcap"
	case t.isFloat():
		return fmt.Sprintf("f%d", t.sizeof())
	case t.isInteger():
		if t.isUnsigned() {
			return fmt.Sprintf("u%d", t.sizeof())
		}
		return fmt.Sprintf("i%d", t.sizeof())
	case t.kind == kMemPtr:
		return "memptr"
	}
	return fmt.Sprintf("k%d:%d", t.kind, t.sizeof())
}

// sigRecord is the name of a struct or a union in a type that units
// must agree on. C's is named by its tag, and its members are kept
// for the root to compare; one without a tag is its members.
func (g *gen) sigRecord(t *ctype, cabi bool) string {
	r := t.rec
	kw := "struct "
	if r.union {
		kw = "union "
	}
	k := ""
	if r.tag != "" {
		k = completeKey(t)
	}
	// (A struct that is declared in a struct of C's which is described
	// by its members is described so too: C has it by its tag alone.)
	inC := cabi && r.inst == nil && r.mtag == "" && r.sc != nil && r.sc.kind == skClass && r.sc.rec != nil && g.sigBusy[r.sc.rec]
	if strings.HasPrefix(k, "c++:") && unitOwn(t, k) && r.complete && !inC {
		// A class that is the unit's own, by a name that no other
		// unit has for it (one with no name, a lambda's, one of an
		// unnamed namespace): what a function with external linkage
		// has of it, an inline function's result, is the same class
		// to C++ in every unit that has the function, and here it
		// is one if it is laid out alike, as a struct of C's is. It
		// is its members, wherever it is named.
		if g.sigBusy == nil {
			g.sigBusy = map[*record]bool{}
		}
		if g.sigBusy[r] {
			return kw + "?"
		}
		g.sigBusy[r] = true
		shape := g.sigMembers(r, cabi)
		delete(g.sigBusy, r)
		return kw + "{" + shape + "}"
	}
	if strings.HasPrefix(k, "c++:") && !r.cdecl && !inC && !r.complete && r.inst == nil && r.mtag == "" && r.sc != nil && r.sc.kind != skClass && len(scopeNames(r.sc)) == 0 {
		// Declared only, outside any namespace: the other unit's,
		// which may have it as a struct of C's if it read its
		// members in C's part of a header (ICU's UEnumeration).
		if cabi {
			return kw + r.tag
		}
		return kw + r.tag + "'"
	}
	if strings.HasPrefix(k, "c++:") && !r.cdecl && !inC && !(cabi && r.inst == nil && r.mtag == "" && k == fmt.Sprintf("c++:%d%s", len(r.tag), r.tag)) {
		// A class of C++'s: one type in every unit, by its name
		// (unitTypeName), whose layouts the root compares.
		return g.mirror(t)
	}
	// (C++ gives a struct that only a typedef names the typedef's name
	// for a tag: so it is C's name of it here too.)
	name := r.tag
	if name == "" {
		name = r.tdName
	}
	if name != "" && !cabi {
		// (Its members are named as C++ names them, where they are
		// classes: another description than the one under a name
		// of C's, kept beside it.)
		name += "'"
	}
	if !r.complete {
		if name == "" {
			return kw + "?"
		}
		return kw + name
	}
	if g.sigBusy == nil {
		g.sigBusy = map[*record]bool{}
	}
	if g.sigBusy[r] {
		if name == "" {
			return kw + "?"
		}
		return kw + name
	}
	// (Once for each struct: a struct's members were described again
	// for every type that named it, which for structs that hold
	// structs that hold structs, as ufbx's scene does, was eleven
	// minutes for one file.)
	memo := sigMemo{r, cabi, inC}
	if key, ok := g.sigDone[memo]; ok {
		return key
	}
	g.sigBusy[r] = true
	shape := g.sigMembers(r, cabi)
	delete(g.sigBusy, r)
	if name != "" {
		key := kw + name
		if old, ok := g.info.Recs[key]; !ok || old == shape {
			if g.info.Recs == nil {
				g.info.Recs = map[string]string{}
			}
			g.info.Recs[key] = shape
			if g.sigDone == nil {
				g.sigDone = map[sigMemo]string{}
			}
			g.sigDone[memo] = key
			return key
		}
		// (Two types of the unit with one name, a tag's and a
		// typedef's: the second is its members.)
	}
	return kw + "{" + shape + "}"
}

// A sigMemo is a struct or union that sigRecord has described, by its
// name, and how it was asked for.
type sigMemo struct {
	r         *record
	cabi, inC bool
}

// sigMembers describes the members of r: where each is, and its type.
func (g *gen) sigMembers(r *record, cabi bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d/%d", r.size, r.align)
	for _, f := range r.fields {
		if f.bits >= 0 {
			fmt.Fprintf(&b, "; %d.%d+%d %s", f.off, f.bitAt, f.bits, g.sigType(f.t, cabi))
			continue
		}
		fmt.Fprintf(&b, "; %d %s", f.off, g.sigType(f.t, cabi))
	}
	return b.String()
}

// sigKey finds the structs and unions that a type names by tag.
var sigKey = regexp.MustCompile(`(struct|union) [A-Za-z_][A-Za-z_0-9]*'?`)

// sizeOfShape is the size and alignment that a struct's members
// (sigMembers) begin with.
func sizeOfShape(shape string) string {
	size, _, _ := strings.Cut(shape, ";")
	return size
}

// sigNumber is the type of a member that is a number, or an array of
// them.
var sigNumber = regexp.MustCompile(`^(\[\d+\])*([uif]\d+|bool)$`)

// sigRecordOf is the type of a member that is a struct or a union by
// its tag, or an array of them.
var sigRecordOf = regexp.MustCompile(`^(\[\d+\])*((struct|union) [A-Za-z_][A-Za-z_0-9]*'?)$`)

// numbersOnly reports whether the members shape of a struct or union
// of the unit in are numbers all the way down: no pointers, and nothing
// that the unit does not know the members of.
func numbersOnly(shape string, in *unitInfo, depth int) bool {
	if depth > 32 {
		return false
	}
	members := strings.Split(shape, "; ")
	for _, m := range members[1:] {
		_, t, ok := strings.Cut(m, " ")
		if !ok {
			return false
		}
		if sigNumber.MatchString(t) {
			continue
		}
		sub := sigRecordOf.FindStringSubmatch(t)
		if sub == nil {
			return false
		}
		inner, ok := in.Recs[sub[2]]
		if !ok || !numbersOnly(inner, in, depth+1) {
			return false
		}
	}
	return true
}

// unitsAgree checks that the units give one type to each name that
// several of them declare.
func unitsAgree(infos []*unitInfo, o options) error {
	type pair struct {
		key  string
		a, b *unitInfo
	}
	same := map[pair]bool{}
	// differ reports the struct or union of C's that the type x of a
	// names and that b has with other members.
	var differ func(x string, a, b *unitInfo) string
	differ = func(x string, a, b *unitInfo) string {
		for _, key := range sigKey.FindAllString(x, -1) {
			ra, ok := a.Recs[key]
			rb, ok2 := b.Recs[key]
			if !ok || !ok2 || same[pair{key, a, b}] {
				continue // (one that a unit has only declared is the other's)
			}
			same[pair{key, a, b}] = true
			if ra != rb {
				if sizeOfShape(ra) == sizeOfShape(rb) && numbersOnly(ra, a, 0) && numbersOnly(rb, b, 0) {
					// Numbers in both, in as many bytes: neither
					// unit finds a pointer in what the other
					// wrote (FreeType's own declaration of
					// HarfBuzz's hb_glyph_info_t has integers
					// where HarfBuzz has unions of them).
					continue
				}
				return key
			}
			if k := differ(ra, a, b); k != "" {
				return k
			}
		}
		return ""
	}
	first := map[string]*unitInfo{}
	for _, in := range infos {
		for _, name := range sorted(in.Sigs) {
			sig := in.Sigs[name]
			old, ok := first[name]
			if !ok {
				first[name] = in
				continue
			}
			was := old.Sigs[name]
			// (An object that the unit only declares says so.)
			wasDecl, sigDecl := strings.HasPrefix(was, "extern "), strings.HasPrefix(sig, "extern ")
			was, sig = strings.TrimPrefix(was, "extern "), strings.TrimPrefix(sig, "extern ")
			if !sameSig(was, sig) && sameNumbers(was, wasDecl, old, sig, sigDecl, in) {
				if !sigDecl {
					first[name] = in
				}
				continue
			}
			if !sameSig(was, sig) && !sameSig(declaredOnly(was, old, sig), declaredOnly(sig, in, was)) {
				return fmt.Errorf("%s and %s declare %s differently:\n\t%s: %s\n\t%s: %s", old.File, in.File, cNameOf(name, o), old.File, was, in.File, sig)
			}
			if key := differ(sig, old, in); key != "" {
				return fmt.Errorf("%s and %s declare %s with a %s that they define differently:\n\t%s: %s\n\t%s: %s", old.File, in.File, cNameOf(name, o), key, old.File, old.Recs[key], in.File, in.Recs[key])
			}
			if strings.HasPrefix(was, "[?]") || wasDecl && !sigDecl {
				first[name] = in
			}
		}
	}
	return nil
}

// sigMirror is a class of C++'s in a type, by the Go name that every
// unit has for it (unitTypeName).
var sigMirror = regexp.MustCompile(`(struct|union)_([A-Za-z_0-9]+)_[0-9a-f]{8}\b`)

// declaredOnly is the type sig of the unit in with each struct or union
// that the unit has only declared, by its tag, written as the class of
// that tag that other, another unit's type of the same name, has in
// it: a type that one of them has only declared is the other's.
// (ICU's UHashtable is declared first in C's part of a header for one
// unit, which never sees its members, and is a class to the unit that
// has them.)
func declaredOnly(sig string, in *unitInfo, other string) string {
	classes := map[string]string{}
	for _, m := range sigMirror.FindAllStringSubmatch(other, -1) {
		classes[m[1]+" "+m[2]] = m[0]
	}
	if len(classes) == 0 {
		return sig
	}
	return sigKey.ReplaceAllStringFunc(sig, func(key string) string {
		if _, ok := in.Recs[key]; ok {
			return key
		}
		if c, ok := classes[strings.TrimSuffix(key, "'")]; ok {
			return c
		}
		return key
	})
}

// sameNumbers reports whether two units' types of an object, which
// differ, are structs of numbers, of which the larger, if one is, is
// the type of the unit that defines the object (decl: the unit only
// declares it): the unit that declares it finds numbers in the bytes
// that it knows of, and nothing else. (ICU's data is declared as its
// header, and defined by Godot as a struct that begins with one.)
func sameNumbers(a string, aDecl bool, ia *unitInfo, b string, bDecl bool, ib *unitInfo) bool {
	ra, ok := ia.Recs[a]
	rb, ok2 := ib.Recs[b]
	if !ok || !ok2 || !numbersOnly(ra, ia, 0) || !numbersOnly(rb, ib, 0) {
		return false
	}
	size := func(shape string) int {
		n, _, _ := strings.Cut(shape, "/")
		v, err := strconv.Atoi(n)
		if err != nil {
			return -1
		}
		return v
	}
	sa, sb := size(ra), size(rb)
	switch {
	case sa < 0 || sb < 0:
		return false
	case sa == sb:
		return true
	case sa > sb:
		return !aDecl
	}
	return !bDecl
}

// sameSig reports whether two units' types of one name agree: an array
// whose length one of them does not know is the other's array.
func sameSig(a, b string) bool {
	if a == b {
		return true
	}
	if strings.HasPrefix(b, "[?]") {
		a, b = b, a
	}
	if elem, ok := strings.CutPrefix(a, "[?]"); ok && strings.HasPrefix(b, "[") {
		if i := strings.Index(b, "]"); i > 0 {
			return b[i+1:] == elem
		}
	}
	return false
}
