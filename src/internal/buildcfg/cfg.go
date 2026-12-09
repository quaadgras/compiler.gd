// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package buildcfg provides access to the build configuration
// described by the current environment. It is for use by build tools
// such as cmd/go or cmd/compile and for setting up go/build's Default context.
//
// Note that it does NOT provide access to the build configuration used to
// build the currently-running binary. For that, use runtime.GOOS etc
// as well as internal/goexperiment.
package buildcfg

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var (
	GOROOT = os.Getenv("GOROOT") // cached for efficiency
	// GOARCHName is $GOARCH as the user gave it, which is what files and
	// build tags are chosen by. GOARCH is the architecture that code is
	// generated for: GOARCH=thasm is arm64's code, laid out for the
	// thasm translator (Thasm is set).
	GOARCHName = envOr("GOARCH", defaultGOARCH)
	GOARCH     = codeArch(GOARCHName)
	Thasm      = GOARCHName == "thasm"
	GOOS       = envOr("GOOS", defaultGOOS)
	GO386      = envOr("GO386", DefaultGO386)
	GOAMD64    = goamd64()
	GOARM      = goarm()
	GOARM64    = goarm64()
	GOMIPS     = gomips()
	GOMIPS64   = gomips64()
	GOPPC64    = goppc64()
	GORISCV64  = goriscv64()
	GOWASM     = gowasm()
	ToolTags   = toolTags()
	GO_LDSO    = defaultGO_LDSO
	GOFIPS140  = gofips140()
	Version    = version
)

// Error is one of the errors found (if any) in the build configuration.
var Error error

// Check exits the program with a fatal error if Error is non-nil.
func Check() {
	if Error != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", filepath.Base(os.Args[0]), Error)
		os.Exit(2)
	}
}

// getenv is where the configuration comes from: the process's
// environment, unless SetTarget gave another.
var getenv = os.Getenv

// codeArch is the architecture whose instructions a GOARCH is made of.
func codeArch(goarch string) string {
	if goarch == "thasm" {
		return "arm64"
	}
	return goarch
}

func envOr(key, value string) string {
	if key == "GOOS" || key == "GOARCH" {
		if v, ok := portableTarget(key); ok {
			return v
		}
	}
	if x := getenv(key); x != "" {
		return x
	}
	return value
}

func goamd64() int {
	switch v := envOr("GOAMD64", DefaultGOAMD64); v {
	case "v1":
		return 1
	case "v2":
		return 2
	case "v3":
		return 3
	case "v4":
		return 4
	}
	Error = fmt.Errorf("invalid GOAMD64: must be v1, v2, v3, v4")
	return int(DefaultGOAMD64[len("v")] - '0')
}

func gofips140() string {
	v := envOr("GOFIPS140", DefaultGOFIPS140)
	switch v {
	case "off", "latest", "inprocess", "certified":
		return v
	}
	if isFIPSVersion(v) {
		return v
	}
	Error = fmt.Errorf("invalid GOFIPS140: must be off, latest, inprocess, certified, or v1.Y.Z")
	return DefaultGOFIPS140
}

// isFIPSVersion reports whether v is a valid FIPS version,
// of the form v1.Y.Z or v1.Y.Z-hhhhhhhh or v1.Y.Z-rcN.
func isFIPSVersion(v string) bool {
	v, ok := strings.CutPrefix(v, "v1.")
	if !ok {
		return false
	}
	if v, ok = cutNum(v); !ok {
		return false
	}
	if v, ok = strings.CutPrefix(v, "."); !ok {
		return false
	}
	if v, ok = cutNum(v); !ok {
		return false
	}
	if v == "" {
		return true
	}
	if v, ok = strings.CutPrefix(v, "-rc"); ok {
		v, ok = cutNum(v)
		return ok && v == ""
	}
	if v, ok = strings.CutPrefix(v, "-"); ok {
		return len(v) == 8
	}
	return false
}

// cutNum skips the leading text matching [0-9]+
// in s, returning the rest and whether such text was found.
func cutNum(s string) (rest string, ok bool) {
	i := 0
	for i < len(s) && '0' <= s[i] && s[i] <= '9' {
		i++
	}
	return s[i:], i > 0
}

type GoarmFeatures struct {
	Version   int
	SoftFloat bool
}

func (g GoarmFeatures) String() string {
	armStr := strconv.Itoa(g.Version)
	if g.SoftFloat {
		armStr += ",softfloat"
	} else {
		armStr += ",hardfloat"
	}
	return armStr
}

func goarm() (g GoarmFeatures) {
	const (
		softFloatOpt = ",softfloat"
		hardFloatOpt = ",hardfloat"
	)
	def := DefaultGOARM
	if GOOS == "android" && GOARCH == "arm" {
		// Android arm devices always support GOARM=7.
		def = "7"
	}
	v := envOr("GOARM", def)

	floatSpecified := false
	if strings.HasSuffix(v, softFloatOpt) {
		g.SoftFloat = true
		floatSpecified = true
		v = v[:len(v)-len(softFloatOpt)]
	}
	if strings.HasSuffix(v, hardFloatOpt) {
		floatSpecified = true
		v = v[:len(v)-len(hardFloatOpt)]
	}

	switch v {
	case "5":
		g.Version = 5
	case "6":
		g.Version = 6
	case "7":
		g.Version = 7
	default:
		Error = fmt.Errorf("invalid GOARM: must start with 5, 6, or 7, and may optionally end in either %q or %q", hardFloatOpt, softFloatOpt)
		g.Version = int(def[0] - '0')
	}

	// 5 defaults to softfloat. 6 and 7 default to hardfloat.
	if !floatSpecified && g.Version == 5 {
		g.SoftFloat = true
	}
	return
}

type Goarm64Features struct {
	Version string
	// Large Systems Extension
	LSE bool
	// ARM v8.0 Cryptographic Extension. It includes the following features:
	// * FEAT_AES, which includes the AESD and AESE instructions.
	// * FEAT_PMULL, which includes the PMULL, PMULL2 instructions.
	// * FEAT_SHA1, which includes the SHA1* instructions.
	// * FEAT_SHA256, which includes the SHA256* instructions.
	Crypto bool
}

func (g Goarm64Features) String() string {
	arm64Str := g.Version
	if g.LSE {
		arm64Str += ",lse"
	}
	if g.Crypto {
		arm64Str += ",crypto"
	}
	return arm64Str
}

func ParseGoarm64(v string) (g Goarm64Features, e error) {
	const (
		lseOpt    = ",lse"
		cryptoOpt = ",crypto"
	)

	g.LSE = false
	g.Crypto = false
	// We allow any combination of suffixes, in any order
	for {
		if strings.HasSuffix(v, lseOpt) {
			g.LSE = true
			v = v[:len(v)-len(lseOpt)]
			continue
		}

		if strings.HasSuffix(v, cryptoOpt) {
			g.Crypto = true
			v = v[:len(v)-len(cryptoOpt)]
			continue
		}

		break
	}

	switch v {
	case "v8.0":
		g.Version = v
	case "v8.1", "v8.2", "v8.3", "v8.4", "v8.5", "v8.6", "v8.7", "v8.8", "v8.9",
		"v9.0", "v9.1", "v9.2", "v9.3", "v9.4", "v9.5":
		g.Version = v
		// LSE extension is mandatory starting from 8.1
		g.LSE = true
	default:
		e = fmt.Errorf("invalid GOARM64: must start with v8.{0-9} or v9.{0-5} and may optionally end in %q and/or %q",
			lseOpt, cryptoOpt)
		g.Version = DefaultGOARM64
	}

	return
}

func goarm64() (g Goarm64Features) {
	g, Error = ParseGoarm64(envOr("GOARM64", DefaultGOARM64))
	return
}

// Returns true if g supports giving ARM64 ISA
// Note that this function doesn't accept / test suffixes (like ",lse" or ",crypto")
func (g Goarm64Features) Supports(s string) bool {
	// We only accept "v{8-9}.{0-9}. Everything else is malformed.
	if len(s) != 4 {
		return false
	}

	major := s[1]
	minor := s[3]

	// We only accept "v{8-9}.{0-9}. Everything else is malformed.
	if major < '8' || major > '9' ||
		minor < '0' || minor > '9' ||
		s[0] != 'v' || s[2] != '.' {
		return false
	}

	g_major := g.Version[1]
	g_minor := g.Version[3]

	if major == g_major {
		return minor <= g_minor
	} else if g_major == '9' {
		// v9.0 diverged from v8.5. This means we should compare with g_minor increased by five.
		return minor <= g_minor+5
	} else {
		return false
	}
}

func gomips() string {
	switch v := envOr("GOMIPS", DefaultGOMIPS); v {
	case "hardfloat", "softfloat":
		return v
	}
	Error = fmt.Errorf("invalid GOMIPS: must be hardfloat, softfloat")
	return DefaultGOMIPS
}

func gomips64() string {
	switch v := envOr("GOMIPS64", DefaultGOMIPS64); v {
	case "hardfloat", "softfloat":
		return v
	}
	Error = fmt.Errorf("invalid GOMIPS64: must be hardfloat, softfloat")
	return DefaultGOMIPS64
}

func goppc64() int {
	switch v := envOr("GOPPC64", DefaultGOPPC64); v {
	case "power8":
		return 8
	case "power9":
		return 9
	case "power10":
		return 10
	}
	Error = fmt.Errorf("invalid GOPPC64: must be power8, power9, power10")
	return int(DefaultGOPPC64[len("power")] - '0')
}

func goriscv64() int {
	switch v := envOr("GORISCV64", DefaultGORISCV64); v {
	case "rva20u64":
		return 20
	case "rva22u64":
		return 22
	case "rva23u64":
		return 23
	}
	Error = fmt.Errorf("invalid GORISCV64: must be rva20u64, rva22u64, rva23u64")
	v := DefaultGORISCV64[len("rva"):]
	i := strings.IndexFunc(v, func(r rune) bool {
		return r < '0' || r > '9'
	})
	year, _ := strconv.Atoi(v[:i])
	return year
}

type gowasmFeatures struct {
	// Legacy features, now always enabled
	//SatConv bool
	//SignExt bool

	// GC keeps Go objects in the WebAssembly garbage-collected heap
	// (typed structs and arrays) instead of linear memory.
	// See doc/gd/wasm-gc.md. With Split, it is the default for
	// GOOS=js: GOWASM=gc is this alone, GOWASM=linear Go's own port.
	GC bool

	// Split, with GC, keeps the bytes of every Go value in linear
	// memory, laid out as Go lays them out, and only its pointers in
	// the garbage-collected heap, in one array of references for each
	// allocation: a pointer is then one kind of object (the address,
	// the array, and where in it the pointers of what it points to
	// start). See stage 15 of doc/gd/wasm-gc.md.
	Split bool

	// Ptr64, with GC and Split, makes a pointer, uintptr and int 8
	// bytes, as in Go's own port. Without it split has 4-byte words
	// (wasm32, laid out as clang's wasm32 lays out C: stage 16 of
	// doc/gd/wasm-gc.md). Registers are 8 bytes either way. GC
	// without Split (the struct model) has 8-byte words always: a
	// pointer to an object of the engine's is, as an integer, an
	// identity that needs more than 32 bits.
	Ptr64 bool
}

// PtrSize is the size in bytes of a pointer, uintptr and int for
// GOARCH=wasm: 4 for GOWASM=gc,split (GOOS=js's default) unless Ptr64
// is set, 8 for GOWASM=gc alone and for Go's own port (GOWASM=linear
// and GOOS=wasip1's default). This is where the word size of
// GOARCH=wasm is chosen; sys.ArchWasm's PtrSize, the SSA config and
// the sizes of types2 and go/types read it, and the tool tag
// wasm.ptr32 says it is 4.
func (f gowasmFeatures) PtrSize() int {
	if f.GC && f.Split && !f.Ptr64 {
		return 4
	}
	return 8
}

func (f gowasmFeatures) String() string {
	var flags []string
	if f.GC {
		flags = append(flags, "gc")
	} else if GOARCH == "wasm" && GOOS == "js" {
		flags = append(flags, "linear")
	}
	if f.Split {
		flags = append(flags, "split")
	}
	if f.Ptr64 {
		flags = append(flags, "ptr64")
	}
	return strings.Join(flags, ",")
}

func gowasm() (f gowasmFeatures) {
	// GOWASM is for GOARCH=wasm alone (gd fork): the compiler asks
	// GOWASM.GC in code for every target, and the environment of a
	// wasm build can name it while the go command builds for another
	// GOARCH (a tool for the host: "GOARCH=wasm GOWASM=gc go tool
	// pprof"; see SetTarget).
	if GOARCH != "wasm" {
		return
	}
	var gc, split, linear, ptr64 bool
	for opt := range strings.SplitSeq(envOr("GOWASM", ""), ",") {
		switch opt {
		case "satconv":
			// ignore, always enabled
		case "signext":
			// ignore, always enabled
		case "gc":
			gc = true
		case "split":
			split = true
		case "linear":
			linear = true
		case "ptr64":
			ptr64 = true
		case "":
			// ignore
		default:
			Error = fmt.Errorf("invalid GOWASM: no such feature %q", opt)
		}
	}
	// What GOOS=js means, unless GOWASM says otherwise, is gc with
	// split. gc alone has Go's structs as the engine's; linear is Go's
	// own port, with every Go value in linear memory and Go's
	// collector. (GOOS=wasip1 is Go's own port unless gc is given: gc
	// needs a host that tells it when an object is collected, which a
	// WASI host is not.)
	js := GOARCH == "wasm" && GOOS == "js"
	switch {
	case linear:
		if gc || split {
			Error = fmt.Errorf("invalid GOWASM: linear is not gc")
		}
	case gc:
		f.GC, f.Split = true, split
	case split:
		if !js {
			Error = fmt.Errorf("invalid GOWASM: split is a feature of gc")
		}
		f.GC, f.Split = true, true
	default:
		f.GC, f.Split = js, js
	}
	if ptr64 {
		if !f.GC {
			Error = fmt.Errorf("invalid GOWASM: ptr64 is a feature of gc")
		}
		f.Ptr64 = true
	}
	return
}

func Getgoextlinkenabled() string {
	return envOr("GO_EXTLINK_ENABLED", defaultGO_EXTLINK_ENABLED)
}

func toolTags() []string {
	tags := experimentTags()
	tags = append(tags, gogoarchTags()...)
	// gd fork: define the "gd" build tag so packages can supply
	// fork-specific files (e.g. graphics.gd wires its resident-
	// callback detection to runtime.graphicsFastcbPCs under this
	// tag). Stock toolchains never set it, so such files simply
	// drop out of stock builds. Note this is a tool tag, not the
	// context Compiler (which stays "gc" — the fork reuses the gc
	// backend, and flipping it would deselect every `gc`-tagged
	// file in the ecosystem).
	tags = append(tags, "gd")
	return tags
}

func experimentTags() []string {
	var list []string
	// For each experiment that has been enabled in the toolchain, define a
	// build tag with the same name but prefixed by "goexperiment." which can be
	// used for compiling alternative files for the experiment. This allows
	// changes for the experiment, like extra struct fields in the runtime,
	// without affecting the base non-experiment code at all.
	for _, exp := range Experiment.Enabled() {
		list = append(list, "goexperiment."+exp)
	}
	return list
}

// GOGOARCH returns the name and value of the GO$GOARCH setting.
// For example, if GOARCH is "amd64" it might return "GOAMD64", "v2".
func GOGOARCH() (name, value string) {
	switch GOARCH {
	case "386":
		return "GO386", GO386
	case "amd64":
		return "GOAMD64", fmt.Sprintf("v%d", GOAMD64)
	case "arm":
		return "GOARM", GOARM.String()
	case "arm64":
		return "GOARM64", GOARM64.String()
	case "mips", "mipsle":
		return "GOMIPS", GOMIPS
	case "mips64", "mips64le":
		return "GOMIPS64", GOMIPS64
	case "ppc64", "ppc64le":
		return "GOPPC64", fmt.Sprintf("power%d", GOPPC64)
	case "riscv64":
		return "GORISCV64", fmt.Sprintf("rva%du64", GORISCV64)
	case "wasm":
		return "GOWASM", GOWASM.String()
	}
	return "", ""
}

func gogoarchTags() []string {
	switch GOARCH {
	case "386":
		return []string{GOARCH + "." + GO386}
	case "amd64":
		var list []string
		for i := 1; i <= GOAMD64; i++ {
			list = append(list, fmt.Sprintf("%s.v%d", GOARCH, i))
		}
		return list
	case "arm":
		var list []string
		for i := 5; i <= GOARM.Version; i++ {
			list = append(list, fmt.Sprintf("%s.%d", GOARCH, i))
		}
		return list
	case "arm64":
		var list []string
		major := int(GOARM64.Version[1] - '0')
		minor := int(GOARM64.Version[3] - '0')
		for i := 0; i <= minor; i++ {
			list = append(list, fmt.Sprintf("%s.v%d.%d", GOARCH, major, i))
		}
		// ARM64 v9.x also includes support of v8.x+5 (i.e. v9.1 includes v8.(1+5) = v8.6).
		if major == 9 {
			for i := 0; i <= minor+5 && i <= 9; i++ {
				list = append(list, fmt.Sprintf("%s.v%d.%d", GOARCH, 8, i))
			}
		}
		return list
	case "mips", "mipsle":
		return []string{GOARCH + "." + GOMIPS}
	case "mips64", "mips64le":
		return []string{GOARCH + "." + GOMIPS64}
	case "ppc64", "ppc64le":
		var list []string
		for i := 8; i <= GOPPC64; i++ {
			list = append(list, fmt.Sprintf("%s.power%d", GOARCH, i))
		}
		return list
	case "riscv64":
		list := []string{GOARCH + "." + "rva20u64"}
		if GORISCV64 >= 22 {
			list = append(list, GOARCH+"."+"rva22u64")
		}
		if GORISCV64 >= 23 {
			list = append(list, GOARCH+"."+"rva23u64")
		}
		return list
	case "wasm":
		var list []string
		// SatConv is always enabled
		list = append(list, GOARCH+".satconv")
		// SignExt is always enabled
		list = append(list, GOARCH+".signext")
		if GOWASM.GC {
			list = append(list, GOARCH+".gc")
		}
		if GOWASM.Split {
			list = append(list, GOARCH+".split")
		}
		if GOWASM.PtrSize() == 4 {
			// Pointers, uintptr and int of 4 bytes: what std splits by
			// word size selects with it (as 386 and arm against amd64).
			list = append(list, GOARCH+".ptr32")
		}
		return list
	}
	return nil
}

// SetTarget recomputes the build configuration (GOOS, GOARCH, their
// variants, the experiments...) from env, as the package computes it
// from the environment when the process starts (gd fork). The go
// command runs compile, asm and link in its own process: it sets the
// configuration to that of the build first, so that they build for
// another GOOS and GOARCH than its own. GOROOT and Version are kept.
func SetTarget(env func(string) string) {
	getenv = env
	Error = nil
	GOARCHName = envOr("GOARCH", defaultGOARCH)
	GOARCH = codeArch(GOARCHName)
	Thasm = GOARCHName == "thasm"
	GOOS = envOr("GOOS", defaultGOOS)
	GO386 = envOr("GO386", DefaultGO386)
	GOAMD64 = goamd64()
	GOARM = goarm()
	GOARM64 = goarm64()
	GOMIPS = gomips()
	GOMIPS64 = gomips64()
	GOPPC64 = goppc64()
	GORISCV64 = goriscv64()
	GOWASM = gowasm()
	GOFIPS140 = gofips140()
	Experiment = experiment() // (before toolTags, which has its tags)
	ToolTags = toolTags()
	FramePointerEnabled = GOARCH == "amd64" || GOARCH == "arm64"
}
