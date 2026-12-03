// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gd

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cmd/compile/internal/base"
	"cmd/compile/internal/ssagen"
	"cmd/internal/bio"
)

// Units (doc/gd/units.md).
//
// A file with the line "//go:unit" before its package clause, first or
// after one line of comment, is compiled by itself,
// as a C file is: it declares every type it uses and every function and
// variable of the package's other files that it names (a function
// without a body, a variable without a value), and nothing of it is
// inlined into another file but what that file defines too
// (//go:dupok). cmd/cc writes such files, one for each C file.
//
// What is gained is that the object of a unit is a function of that
// file alone, so it is kept: a build compiles the units that changed,
// several at a time, and takes the others' objects from the cache. The
// package's other files are compiled together as ever, and the units'
// objects follow theirs in the package's archive, where the linker
// binds what they define and declare by name (-unit).

const unitMarker = "//go:unit\n"

// isUnitFile reports whether the Go file has the unit marker: its
// first line, or its second after a comment (// Code generated ...).
func isUnitFile(name string) bool {
	f, err := os.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	var buf [512]byte
	n, _ := io.ReadFull(f, buf[:])
	head := string(buf[:n])
	if strings.HasPrefix(head, unitMarker) {
		return true
	}
	first, rest, ok := strings.Cut(head, "\n")
	return ok && strings.HasPrefix(first, "//") && strings.HasPrefix(rest, unitMarker)
}

// splitUnits separates the files to compile into the units and the rest.
func splitUnits(files []string) (units, rest []string) {
	for _, f := range files {
		if strings.HasSuffix(f, ".go") && isUnitFile(f) {
			units = append(units, f)
		} else {
			rest = append(rest, f)
		}
	}
	return
}

// unitCacheDir is where the objects of units are kept: with the go
// command's cache, which go clean -cache removes. It is "" if there is
// to be no cache.
func unitCacheDir() string {
	dir := os.Getenv("GOCACHE")
	if dir == "off" {
		return ""
	}
	if dir == "" {
		c, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(c, "go-build")
	}
	return filepath.Join(dir, "gd-units")
}

// unitArgs sorts the compiler's arguments, without its files, into
// those that a unit's compilation is given too, which with the file say
// what its object is (keyed), and those that do not change the object
// (the directory that -trimpath removes, where the imports are).
func unitArgs(gd *base.Invocation, args []string) (keyed, pass []string, importcfg string) {
	type boolFlag interface{ IsBoolFlag() bool }
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			break // the files
		}
		if a == "--" {
			break
		}
		name := strings.TrimLeft(a, "-")
		val, hasVal := "", false
		if j := strings.IndexByte(name, '='); j >= 0 {
			name, val, hasVal = name[:j], name[j+1:], true
		}
		all := []string{a}
		if f := gd.Flagset.Lookup(name); f != nil && !hasVal {
			if b, ok := f.Value.(boolFlag); !ok || !b.IsBoolFlag() {
				if i+1 < len(args) {
					i++
					val = args[i]
					all = append(all, val)
				}
			}
		}
		switch name {
		case "o", "linkobj", "asmhdr", "symabis", "complete", "unit", "c",
			"bench", "cpuprofile", "memprofile", "blockprofile", "mutexprofile", "traceprofile",
			"embedcfg", "buildid", "pgoprofile":
			// The package's, or this compilation's own.
		case "importcfg":
			importcfg = val
			pass = append(pass, all...)
		case "trimpath":
			pass = append(pass, all...)
		default:
			keyed = append(keyed, all...)
		}
	}
	return
}

// importsKey is what the import configuration says, as far as an
// object depends on it: each package with the build id of its file.
func importsKey(importcfg string) string {
	if importcfg == "" {
		return ""
	}
	data, err := os.ReadFile(importcfg)
	if err != nil {
		return "unreadable"
	}
	var b strings.Builder
	for _, line := range strings.Split(string(data), "\n") {
		rest, ok := strings.CutPrefix(line, "packagefile ")
		if !ok {
			b.WriteString(line)
			b.WriteByte('\n')
			continue
		}
		path, file, _ := strings.Cut(rest, "=")
		fmt.Fprintf(&b, "packagefile %s %s\n", path, packageID(file))
	}
	return b.String()
}

// packageID is what says which compilation the package file is: its
// build id, which is in the first lines of the archive (the compiler
// is built without cmd/internal/buildid when it is bootstrapped), or
// failing that the file's size and time.
func packageID(file string) string {
	f, err := os.Open(file)
	if err != nil {
		return file
	}
	defer f.Close()
	var buf [1024]byte
	n, _ := io.ReadFull(f, buf[:])
	const mark = "build id \""
	if i := bytes.Index(buf[:n], []byte(mark)); i >= 0 {
		rest := buf[i+len(mark) : n]
		if j := bytes.IndexByte(rest, '"'); j >= 0 {
			return string(rest[:j])
		}
	}
	if st, err := f.Stat(); err == nil {
		return fmt.Sprintf("%s %d %d", file, st.Size(), st.ModTime().UnixNano())
	}
	return file
}

// compilerKey says which compiler this is.
func compilerKey() string {
	exe, err := os.Executable()
	if err != nil {
		return runtime.Version()
	}
	st, err := os.Stat(exe)
	if err != nil {
		return runtime.Version()
	}
	return fmt.Sprintf("%s %s %d %d", runtime.Version(), exe, st.Size(), st.ModTime().UnixNano())
}

// compileUnits compiles the units, or takes their objects from the
// cache, and returns the objects' files in the units' order.
//
// Unless -d=nounitesc, each unit is first analysed by itself, or its
// summary taken from the cache (unitesc.go), and is then compiled with
// what was found of the functions that it declares: its object's key is
// that of its file and those.
func compileUnits(archInit func(*ssagen.ArchInfo), gd *base.Invocation, args, units []string) []string {
	keyed, pass, importcfg := unitArgs(gd, args)
	common := sha256.New()
	fmt.Fprintf(common, "gd unit 2\n%s\n%s\n%q\n%s", compilerKey(), *gd.Flag.LowerP, keyed, importsKey(importcfg))
	commonSum := common.Sum(nil)

	dir := unitCacheDir()
	if dir == "" {
		tmp, err := os.MkdirTemp("", "gd-units")
		if err != nil {
			gd.Fatalf("units: %v", err)
		}
		dir = tmp
		gd.AtExit(func() { os.RemoveAll(tmp) })
	}

	// The key of each unit's file.
	keys := make([]string, len(units))
	for i, u := range units {
		src, err := os.ReadFile(u)
		if err != nil {
			gd.Fatalf("units: %v", err)
		}
		h := sha256.New()
		h.Write(commonSum)
		h.Write(src)
		keys[i] = fmt.Sprintf("%x", h.Sum(nil))
	}
	cached := func(file string) bool {
		st, err := os.Stat(file)
		if err != nil {
			return false
		}
		if now := time.Now(); now.Sub(st.ModTime()) > time.Hour {
			os.Chtimes(file, now, now) // used: trimUnitCache keeps it
		}
		return true
	}

	useEsc := gd.Debug.NoUnitEsc == 0
	var escs []string // the inputs of -unitesc, by unit
	objs := make([]string, len(units))
	if useEsc {
		sums := make([]string, len(units))
		var todo []int
		for i, k := range keys {
			sums[i] = filepath.Join(dir, k[:2], k+".esc")
			if !cached(sums[i]) {
				todo = append(todo, i)
			}
		}
		if gd.Debug.Units != 0 {
			fmt.Fprintf(os.Stderr, "units: %d of %d to analyse\n", len(todo), len(units))
		}
		runUnits(archInit, gd, units, todo, sums, func(i int, out string) []string {
			a := append(append([]string(nil), keyed...), pass...)
			return append(a, "-unit", "-unitsum", out, units[i])
		})

		// What each function that a unit defines was found to do,
		// from the first unit that defines it.
		defined := make(map[string]string)
		declared := make([][]string, len(units))
		for i, file := range sums {
			data, err := os.ReadFile(file)
			if err != nil {
				gd.Fatalf("units: %v", err)
			}
			for _, line := range strings.Split(string(data), "\n") {
				kind, rest, _ := strings.Cut(line, "\t")
				switch kind {
				case unitSumDefined:
					name, sum, _ := strings.Cut(rest, "\t")
					if _, ok := defined[name]; !ok {
						defined[name] = sum
					}
				case unitSumDeclared:
					declared[i] = append(declared[i], rest)
				}
			}
		}
		escs = make([]string, len(units))
		for i, k := range keys {
			var b strings.Builder
			for _, name := range declared[i] {
				if sum, ok := defined[name]; ok {
					b.WriteString(name + "\t" + sum + "\n")
				}
			}
			escs[i] = b.String()
			h := sha256.New()
			io.WriteString(h, k)
			io.WriteString(h, escs[i])
			k2 := fmt.Sprintf("%x", h.Sum(nil))
			objs[i] = filepath.Join(dir, k2[:2], k2+".o")
		}
	} else {
		for i, k := range keys {
			objs[i] = filepath.Join(dir, k[:2], k+".o")
		}
	}

	var todo []int
	for i, o := range objs {
		if !cached(o) {
			todo = append(todo, i)
		}
	}
	if gd.Debug.Units != 0 {
		fmt.Fprintf(os.Stderr, "units: %d of %d to compile\n", len(todo), len(units))
	}
	if len(todo) == 0 {
		return objs
	}
	var escDir string
	if useEsc {
		tmp, err := os.MkdirTemp("", "gd-unitesc")
		if err != nil {
			gd.Fatalf("units: %v", err)
		}
		defer os.RemoveAll(tmp)
		escDir = tmp
	}
	procs := runtime.GOMAXPROCS(0)
	each := max(1, min(4, procs/min(procs, len(todo))))
	runUnits(archInit, gd, units, todo, objs, func(i int, out string) []string {
		a := append(append([]string(nil), keyed...), pass...)
		if useEsc {
			f := filepath.Join(escDir, strconv.Itoa(i))
			if err := os.WriteFile(f, []byte(escs[i]), 0o666); err != nil {
				gd.Fatalf("units: %v", err)
			}
			a = append(a, "-unitesc", f)
		}
		return append(a, "-unit", fmt.Sprintf("-c=%d", each), "-o", out, units[i])
	})
	trimUnitCache(dir, append(objs, escFiles(dir, keys, useEsc)...))
	return objs
}

// escFiles returns the units' summaries' files, which the cache keeps.
func escFiles(dir string, keys []string, useEsc bool) []string {
	if !useEsc {
		return nil
	}
	var files []string
	for _, k := range keys {
		files = append(files, filepath.Join(dir, k[:2], k+".esc"))
	}
	return files
}

// runUnits runs the compiler on the units todo, several at a time, with
// the arguments that args returns, each writing the file of outs, and
// exits if one fails.
func runUnits(archInit func(*ssagen.ArchInfo), gd *base.Invocation, units []string, todo []int, outs []string, args func(i int, out string) []string) {
	if len(todo) == 0 {
		return
	}
	// Several at a time, each with a few threads of its own for the
	// functions of a large one.
	procs := runtime.GOMAXPROCS(0)
	par := min(procs, len(todo))
	sem := make(chan struct{}, par)
	// And no more at a time than the memory that is free has room
	// for: a unit's compilation is taken to need sixty times its
	// source and a quarter of a gigabyte, and a unit that would need
	// more than there is is compiled by itself.
	budget := newMemBudget()
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := false
	fail := func(err error) {
		mu.Lock()
		failed = true
		mu.Unlock()
		if err != nil {
			fmt.Fprintf(os.Stderr, "units: %v\n", err)
		}
	}
	for _, i := range todo {
		wg.Add(1)
		need := int64(256 << 20)
		if st, err := os.Stat(units[i]); err == nil {
			need += 60 * st.Size()
		}
		need = budget.take(need)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer budget.give(need)
			defer func() { <-sem }()
			if err := os.MkdirAll(filepath.Dir(outs[i]), 0o777); err != nil {
				fail(err)
				return
			}
			tmp := fmt.Sprintf("%s.%d.tmp", outs[i], os.Getpid())
			sub := &base.Invocation{InProcess: true, Stderr: gd.Stderr, Stdout: gd.Stdout}
			a := args(i, tmp)
			done := make(chan struct{})
			go func() {
				defer close(done)
				Main(archInit, sub, a)
			}()
			<-done
			sub.RunAtExitFuncs()
			if sub.Status != 0 {
				os.Remove(tmp)
				fail(nil)
				return
			}
			if err := os.Rename(tmp, outs[i]); err != nil {
				fail(err)
			}
		}(i)
	}
	wg.Wait()
	if failed {
		gd.ErrorExit()
	}
}

// A memBudget is the memory that compilations running at one time may
// take: half of what the system says is free, or no limit where it
// does not say.
type memBudget struct {
	mu    sync.Mutex
	cond  *sync.Cond
	total int64
	used  int64
}

func newMemBudget() *memBudget {
	b := &memBudget{}
	b.cond = sync.NewCond(&b.mu)
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			f := strings.Fields(line)
			if len(f) >= 2 && f[0] == "MemAvailable:" {
				if kb, err := strconv.ParseInt(f[1], 10, 64); err == nil {
					b.total = kb * 1024 / 2
				}
			}
		}
	}
	return b
}

// take waits until n bytes are free, or all of it for an n that is
// more than there is, and returns what it took.
func (b *memBudget) take(n int64) int64 {
	if b.total <= 0 {
		return 0
	}
	n = min(n, b.total)
	b.mu.Lock()
	for b.used+n > b.total {
		b.cond.Wait()
	}
	b.used += n
	b.mu.Unlock()
	return n
}

func (b *memBudget) give(n int64) {
	if n == 0 {
		return
	}
	b.mu.Lock()
	b.used -= n
	b.mu.Unlock()
	b.cond.Broadcast()
}

// unitCacheMax is how much the objects of units may take, in bytes:
// 10 GB, or $GDUNITCACHE megabytes.
func unitCacheMax() int64 {
	if s := os.Getenv("GDUNITCACHE"); s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
			return n << 20
		}
	}
	return 10 << 30
}

// trimUnitCache removes the objects that were used longest ago, if
// those of the cache take more than it may: down to three quarters of
// that. The objects of this compilation, keep, stay. (A program of
// hundreds of units is gigabytes of objects, and each change to what
// makes them, the compiler or cmd/cc, makes all of them again.)
func trimUnitCache(dir string, keep []string) {
	limit := unitCacheMax()
	type entry struct {
		name string
		size int64
		used time.Time
	}
	var all []entry
	var total int64
	subs, _ := os.ReadDir(dir)
	for _, sub := range subs {
		if !sub.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(dir, sub.Name()))
		for _, f := range files {
			info, err := f.Info()
			if err != nil || !strings.HasSuffix(f.Name(), ".o") && !strings.HasSuffix(f.Name(), ".esc") {
				continue
			}
			all = append(all, entry{filepath.Join(dir, sub.Name(), f.Name()), info.Size(), info.ModTime()})
			total += info.Size()
		}
	}
	if total <= limit {
		return
	}
	kept := make(map[string]bool, len(keep))
	for _, k := range keep {
		kept[k] = true
	}
	sort.Slice(all, func(i, j int) bool { return all[i].used.Before(all[j].used) })
	for _, e := range all {
		if total <= limit/4*3 {
			break
		}
		if kept[e.name] {
			continue
		}
		if os.Remove(e.name) == nil {
			total -= e.size
		}
	}
}

// dumpUnitObj writes a unit's object by itself: what an archive's entry
// for it holds.
func dumpUnitObj(gd *base.Invocation) {
	bout, err := bio.Create(gd.Flag.LowerO)
	if err != nil {
		gd.FlushErrors()
		fmt.Printf("can't create %s: %v\n", gd.Flag.LowerO, err)
		gd.ErrorExit()
	}
	dumpLinkerObj(gd, bout)
	if err := bout.Close(); err != nil {
		gd.FlushErrors()
		fmt.Printf("error while writing to file %s: %v\n", gd.Flag.LowerO, err)
		gd.ErrorExit()
	}
}

// dumpUnitObjs writes the entries of the units' objects, after the
// package's own.
func dumpUnitObjs(gd *base.Invocation, bout *bio.Writer) {
	for i, name := range gd.UnitObjs {
		data, err := os.ReadFile(name)
		if err != nil {
			gd.Fatalf("units: %v", err)
		}
		if !bytes.HasPrefix(data, []byte("go object ")) {
			gd.Fatalf("units: %s is not an object", name)
		}
		start := startArchiveEntry(bout)
		bout.Write(data)
		finishArchiveEntry(bout, start, fmt.Sprintf("u%06d.o", i))
	}
}
