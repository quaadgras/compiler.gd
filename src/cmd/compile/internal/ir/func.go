// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ir

import (
	"cmd/compile/internal/base"
	"cmd/compile/internal/types"
	"cmd/internal/hash"
	"cmd/internal/obj"
	"cmd/internal/objabi"
	"cmd/internal/src"
	"encoding/base64"
	"fmt"
	"internal/buildcfg"
	"unicode/utf8"
)

// A Func corresponds to a single function in a Go program
// (and vice versa: each function is denoted by exactly one *Func).
//
// There are multiple nodes that represent a Func in the IR.
//
// The ONAME node (Func.Nname) is used for plain references to it.
// The ODCLFUNC node (the Func itself) is used for its declaration code.
// The OCLOSURE node (Func.OClosure) is used for a reference to a
// function literal.
//
// An imported function will have an ONAME node which points to a Func
// with an empty body.
// A declared function or method has an ODCLFUNC (the Func itself) and an ONAME.
// A function literal is represented directly by an OCLOSURE, but it also
// has an ODCLFUNC (and a matching ONAME) representing the compiled
// underlying form of the closure, which accesses the captured variables
// using a special data structure passed in a register.
//
// A method declaration is represented like functions, except f.Sym
// will be the qualified method name (e.g., "T.m").
//
// A method expression (T.M) is represented as an OMETHEXPR node,
// in which n.Left and n.Right point to the type and method, respectively.
// Each distinct mention of a method expression in the source code
// constructs a fresh node.
//
// A method value (t.M) is represented by ODOTMETH/ODOTINTER
// when it is called directly and by OMETHVALUE otherwise.
// These are like method expressions, except that for ODOTMETH/ODOTINTER,
// the method name is stored in Sym instead of Right.
// Each OMETHVALUE ends up being implemented as a new
// function, a bit like a closure, with its own ODCLFUNC.
// The OMETHVALUE uses n.Func to record the linkage to
// the generated ODCLFUNC, but there is no
// pointer from the Func back to the OMETHVALUE.
type Func struct {
	// if you add or remove a field, don't forget to update sizeof_test.go

	miniNode
	Body Nodes

	Nname    *Name        // ONAME node
	OClosure *ClosureExpr // OCLOSURE node

	// ONAME nodes for all params/locals for this func/closure, does NOT
	// include closurevars until transforming closures during walk.
	// Names must be listed PPARAMs, PPARAMOUTs, then PAUTOs,
	// with PPARAMs and PPARAMOUTs in order corresponding to the function signature.
	// Anonymous and blank params are declared as ~pNN (for PPARAMs) and ~rNN (for PPARAMOUTs).
	Dcl []*Name

	// ClosureVars lists the free variables that are used within a
	// function literal, but formally declared in an enclosing
	// function. The variables in this slice are the closure function's
	// own copy of the variables, which are used within its function
	// body. They will also each have IsClosureVar set, and will have
	// Byval set if they're captured by value.
	ClosureVars []*Name

	// Enclosed functions that need to be compiled.
	// Populated during walk.
	Closures []*Func

	// Parent of a closure
	ClosureParent *Func

	// Parents records the parent scope of each scope within a
	// function. The root scope (0) has no parent, so the i'th
	// scope's parent is stored at Parents[i-1].
	Parents []ScopeID

	// Marks records scope boundary changes.
	Marks []Mark

	FieldTrack map[*obj.LSym]struct{}
	DebugInfo  any
	LSym       *obj.LSym // Linker object in this function's native ABI (Func.ABI)

	Inl *Inline

	// RangeParent, if non-nil, is the first non-range body function containing
	// the closure for the body of a range function.
	RangeParent *Func

	// funcLitGen, rangeLitGen and goDeferGen track how many closures have been
	// created in this function for function literals, range-over-func loops,
	// and go/defer wrappers, respectively. Used by closureName for creating
	// unique function names.
	// Tracking goDeferGen separately avoids wrappers throwing off
	// function literal numbering (e.g., runtime/trace_test.TestTraceSymbolize.func11).
	funcLitGen  int32
	rangeLitGen int32
	goDeferGen  int32

	Label int32 // largest auto-generated label in this function

	Endlineno src.XPos
	WBPos     src.XPos // position of first write barrier; see SetWBPos

	Pragma PragmaFlag // go:xxx function annotations

	// EscMask summarises the per-parameter escape profile of this
	// function's body as one bit per formal argument (receiver +
	// declared params, in ABI order). Bit k+1 is set iff argument k
	// can reach the heap under some call path. Bit 0 is reserved as
	// a discriminator for a future dynamic-mask-fn encoding (see
	// doc/gd/escape-bits.md Phase F): a mask word with bit 0 = 1
	// will mean "word & ~1 is a fn pointer; call it to compute the
	// mask." Phase A populates only the static form (bit 0 = 0).
	//
	// Populated at the end of escape analysis from each param's
	// leaks tag. Unused args, scalar args, and args beyond bit 62
	// keep bit clear (scalars can't escape; over-width signatures
	// fall back to conservative "all ones" at the consumer).
	EscMask uint64

	// GdForwarder, when non-nil, classifies this function as a
	// trivial Phase-F forwarder: its body delegates one indirect
	// call to the same args, so the dynamic mask can be derived
	// at runtime from the delegate's mask. The pointer recovers
	// the inner-call expression so F4's compute-fn synthesis can
	// emit the right load. Detected by escape.DetectForwarders
	// after the leaks computation (so the pattern matcher can
	// correlate body shape with escape facts). See
	// doc/gd/escape-bits.md §F3.
	GdForwarder *GdForwarderInfo

	// GdForwarderSynthRegistered marks a synthesised
	// forwarder-compute-fn (Phase F4) that has already been
	// appended to typecheck.Target.Funcs. Multiple wrappers
	// referencing the same synth share the cfn pointer; only
	// the first registration may add it to the compile queue,
	// otherwise gc.prepareFunc → ir.InitLSym fires twice.
	GdForwarderSynthRegistered bool

	// FreshResult reports that the function only returns the address
	// of an object that it allocates (abi.FuncFlagFreshResult).
	FreshResult bool

	flags bitset16

	// ABI is a function's "definition" ABI. This is the ABI that
	// this function's generated code is expecting to be called by.
	//
	// For most functions, this will be obj.ABIInternal. It may be
	// a different ABI for functions defined in assembly or ABI wrappers.
	//
	// This is included in the export data and tracked across packages.
	ABI obj.ABI
	// ABIRefs is the set of ABIs by which this function is referenced.
	// For ABIs other than this function's definition ABI, the
	// compiler generates ABI wrapper functions. This is only tracked
	// within a package.
	ABIRefs obj.ABISet

	NumDefers  int32 // number of defer calls in the function
	NumReturns int32 // number of explicit returns in the function

	// NWBRCalls records the LSyms of functions called by this
	// function for go:nowritebarrierrec analysis. Only filled in
	// if nowritebarrierrecCheck != nil.
	NWBRCalls *[]SymAndPos

	// For wrapper functions, WrappedFunc point to the original Func.
	// Currently only used for go/defer wrappers.
	WrappedFunc *Func

	// GDUnsafe is the name of the function of the Godot engine's that the
	// function is (the //gd:unsafe directive), or "".
	GDUnsafe string

	// GDTag is the name in the //gd:name comment on the function's first
	// line, if there is one: which of the Godot engine's functions the
	// function is (see GDBuiltin).
	GDTag string

	// WasmImport is used by the //go:wasmimport directive to store info about
	// a WebAssembly function import.
	WasmImport *WasmImport
	// WasmExport is used by the //go:wasmexport directive to store info about
	// a WebAssembly function export.
	WasmExport *WasmExport
	// LocalBitsVar is, if not nil, the variable that has the bits of
	// the call that the function was called by (runtime.localBitsCount):
	// the function takes them when it starts. TakesLocalBits says the
	// same of a function of another package, where a caller may then
	// set them: a caller that sets them for a function that does not
	// take them wastes its time, no more.
	LocalBitsVar   *Name
	TakesLocalBits bool

	// Consumes has bit k set if the function hands over what its
	// k'th parameter (the receiver first) points to, to a sync.Pool
	// or to a function that does, and does nothing else that keeps
	// it; OwnedResult, that what the function returns is an object
	// that nobody else has, or that is shared (escape analysis,
	// move.go).
	Consumes    uint16
	OwnedResult bool
	// PoolResult is whether an object that the function returns as
	// OwnedResult may be one that a sync.Pool gave: it is then shared,
	// where one that the function allocated is as local as its caller
	// says.
	PoolResult bool

	// KeptChecked has bit k set if all that keeps the pointer that
	// is the function's k'th parameter (the receiver first) is a
	// function that is only known when the program runs, and the
	// call of that one shares the object if its escape mask says
	// that it keeps the argument (escape analysis, move.go): for
	// the callers that would hand the object over, the function
	// does not keep it.
	KeptChecked uint16
	// KeptByRecv has, of those bits, the ones of the parameters that
	// are the receiver of a call of a method of an interface, here or
	// in a function that this one passes them to: a method of the
	// argument's own type may keep it, which the caller answers for
	// by that type (escape analysis, recv.go).
	KeptByRecv uint16
	// KeptByAny has the ones of the parameters that are asserted to
	// have other methods than their interface type's: the caller
	// answers for every method of the argument's type.
	KeptByAny uint16
	// KeptCalls has the ones of the parameters that are passed to a
	// call that checks: the object is then shared if the function
	// that is called keeps it, so it cannot be a local one. Of the
	// others only methods of their own are called.
	KeptCalls uint16
	// DeepBits has bit k set if the function reads the bit of its
	// k'th parameter (the receiver first) for a store in an object
	// that the parameter reaches: the caller sets it only if every
	// object that the argument reaches is local. DirtyInto has the
	// parameters in whose structures the function may store what its
	// caller does not know. ResultExact is whether what the function
	// returns is local exactly when its caller says that the results
	// stay local (escape's groups.go).
	DeepBits    uint16
	DirtyInto   uint16
	ResultExact bool
	// ShareOpaque says that the function, or one that it calls, does
	// with pointers what their types do not say (unsafe.Pointer): of
	// what it shares, a caller cannot tell by type what is not shared
	// (escape's typed.go).
	ShareOpaque bool
	// ResultDeep has the parameters in whose structures the function
	// stores what it returns, or what that reaches: the results are
	// local only if the bits of those parameters are set too, and
	// the caller's results are among what its arguments reach.
	ResultDeep uint16
	// ResultLinks and ResultStores are what else the results are
	// local only if, where ResultExact: the classes of functions that
	// are only known when the program runs to which they are passed
	// (none may share them, nor store in what they reach), and those
	// of which they are the receivers (none may store in what they
	// reach). The caller asks the same of what it has of the results.
	ResultLinks  []ShareLink
	ResultStores []ShareLink
	// ResultFrom has the parameters whose structures what the
	// function returns may be loaded from, or be: the results are
	// local only if what the arguments of those reach is (the caller
	// asks it as of its own loads).
	ResultFrom uint16
	// StoresInto has the parameters in whose structures the function
	// may store anything at all: that is all that a caller which
	// cannot say what it knows of them (through a function value, or
	// in the function's own batch) has to go by.
	StoresInto uint16

	// ParamShares says, for each of the receiver and the parameters,
	// where another goroutine may reach what the function is passed:
	// the escape tags only say that it is in the heap. Nil if it is
	// not known. See escape/callbits.go.
	ParamShares []ParamShare
}

// WasmImport stores metadata associated with the //go:wasmimport pragma.
type WasmImport struct {
	Module string
	Name   string
}

// WasmExport stores metadata associated with the //go:wasmexport pragma.
type WasmExport struct {
	Name string
}

// GdForwarderShape classifies what kind of inner call a Phase-F
// trivial forwarder (Func.GdForwarder) delegates to. F4's
// compute-fn synthesis branches on this.
type GdForwarderShape uint8

const (
	GdForwarderUnknown GdForwarderShape = iota
	// GdForwarderRecvField: body is `return w.field.M(args)`
	// where w is the (pointer) receiver and field is a struct
	// field of iface or func type. The compute fn reads the
	// delegate's mask via the receiver.
	GdForwarderRecvField
	// GdForwarderCapture: body of a closure literal whose only
	// outward-flowing capture is an iface or func value, called
	// with the closure's params unchanged. The compute fn reads
	// the delegate's mask via the closure-value carrier (which
	// is also the closure struct holding the captures).
	GdForwarderCapture
)

// GdForwarderInfo records the pieces F4 needs to synthesise a
// compute fn for the forwarder. Populated by escape.DetectForwarders.
type GdForwarderInfo struct {
	// Shape of the inner-call delegate (receiver field, capture).
	Shape GdForwarderShape
	// InnerCall is the body's single OCALL/OCALLFUNC/OCALLINTER
	// expression that the wrapper delegates to. F4 reads its
	// receiver/callee shape to emit the synthesized fn body.
	InnerCall *CallExpr
	// MethodIdx (iface case): the method's slot index within the
	// inner iface's method table. Used by F4 to emit the load
	// `inner.itab.Fun[MethodIdx].mask`.
	MethodIdx int
	// FieldOffset (recv-field case): byte offset of the inner-
	// iface field within the wrapper's receiver type. F4 bakes
	// this into the synthesized compute fn as a compile-time
	// constant so the runtime helper can do a single
	// `*(carrier + FieldOffset)` load to reach the iface.
	FieldOffset int64
	// SyntheticComputeFn is the compute fn F4 synthesised for
	// this forwarder, or nil if synthesis hasn't run yet (or
	// was skipped for an unsupported shape). FinalizeItabMasks
	// and WriteFuncSyms install its funcsym (with bit 0 set)
	// into the wrapper's mask carrier. See
	// doc/gd/escape-bits.md §F4.
	SyntheticComputeFn *Func
}

// NewFunc returns a new Func with the given name and type.
//
// fpos is the position of the "func" token, and npos is the position
// of the name identifier.
//
// TODO(mdempsky): I suspect there's no need for separate fpos and
// npos.
func NewFunc(gd *base.Invocation, fpos, npos src.XPos, sym *types.Sym, typ *types.Type) *Func {
	name := NewNameAt(gd, npos, sym, typ)
	name.Class = PFUNC
	sym.SetFunc(true)

	fn := &Func{Nname: name}
	fn.pos = fpos
	fn.op = ODCLFUNC
	// Most functions are ABIInternal. The importer or symabis
	// pass may override this.
	fn.ABI = obj.ABIInternal
	fn.SetTypecheck(1)

	name.Func = fn

	return fn
}

func (f *Func) isStmt() {}

func (n *Func) copy() Node                                   { panic(n.no("copy")) }
func (n *Func) doChildren(do func(Node) bool) bool           { return doNodes(n.Body, do) }
func (n *Func) doChildrenWithHidden(do func(Node) bool) bool { return doNodes(n.Body, do) }
func (n *Func) editChildren(edit func(Node) Node)            { editNodes(n.Body, edit) }
func (n *Func) editChildrenWithHidden(edit func(Node) Node)  { editNodes(n.Body, edit) }

func (f *Func) Type() *types.Type                { return f.Nname.Type() }
func (f *Func) Sym() *types.Sym                  { return f.Nname.Sym() }
func (f *Func) Linksym() *obj.LSym               { return f.Nname.Linksym() }
func (f *Func) LinksymABI(abi obj.ABI) *obj.LSym { return f.Nname.LinksymABI(abi) }

// An Inline holds fields used for function bodies that can be inlined.
type Inline struct {
	Cost int32 // heuristic cost of inlining this function

	// Copy of Func.Dcl for use during inlining. This copy is needed
	// because the function's Dcl may change from later compiler
	// transformations. This field is also populated when a function
	// from another package is imported and inlined.
	Dcl     []*Name
	HaveDcl bool // whether we've loaded Dcl

	// Function properties, encoded as a string (these are used for
	// making inlining decisions). See cmd/compile/internal/inline/inlheur.
	Properties string

	// CanDelayResults reports whether it's safe for the inliner to delay
	// initializing the result parameters until immediately before the
	// "return" statement.
	CanDelayResults bool
}

// A Mark represents a scope boundary.
type Mark struct {
	// Pos is the position of the token that marks the scope
	// change.
	Pos src.XPos

	// Scope identifies the innermost scope to the right of Pos.
	Scope ScopeID
}

// A ScopeID represents a lexical scope within a function.
type ScopeID int32

const (
	funcDupok                    = 1 << iota // duplicate definitions ok
	funcWrapper                              // hide frame from users (elide in tracebacks, don't count as a frame for recover())
	funcABIWrapper                           // is an ABI wrapper (also set flagWrapper)
	funcNeedctxt                             // function uses context register (has closure variables)
	funcHasDefer                             // contains a defer statement
	funcNilCheckDisabled                     // disable nil checks when compiling this function
	funcInlinabilityChecked                  // inliner has already determined whether the function is inlinable
	funcNeverReturns                         // function never returns (in most cases calls panic(), os.Exit(), or equivalent)
	funcOpenCodedDeferDisallowed             // can't do open-coded defers
	funcClosureResultsLost                   // closure is called indirectly and we lost track of its results; used by escape analysis
	funcPackageInit                          // compiler emitted .init func for package
)

type SymAndPos struct {
	Sym *obj.LSym // LSym of callee
	Pos src.XPos  // line of call
}

func (f *Func) Dupok() bool               { return f.flags.load()&funcDupok != 0 }
func (f *Func) Wrapper() bool             { return f.flags.load()&funcWrapper != 0 }
func (f *Func) ABIWrapper() bool          { return f.flags.load()&funcABIWrapper != 0 }
func (f *Func) Needctxt() bool            { return f.flags.load()&funcNeedctxt != 0 }
func (f *Func) HasDefer() bool            { return f.flags.load()&funcHasDefer != 0 }
func (f *Func) NilCheckDisabled() bool    { return f.flags.load()&funcNilCheckDisabled != 0 }
func (f *Func) InlinabilityChecked() bool { return f.flags.load()&funcInlinabilityChecked != 0 }
func (f *Func) NeverReturns() bool        { return f.flags.load()&funcNeverReturns != 0 }
func (f *Func) OpenCodedDeferDisallowed() bool {
	return f.flags.load()&funcOpenCodedDeferDisallowed != 0
}
func (f *Func) ClosureResultsLost() bool { return f.flags.load()&funcClosureResultsLost != 0 }
func (f *Func) IsPackageInit() bool      { return f.flags.load()&funcPackageInit != 0 }

func (f *Func) SetDupok(b bool)                    { f.flags.set(funcDupok, b) }
func (f *Func) SetWrapper(b bool)                  { f.flags.set(funcWrapper, b) }
func (f *Func) SetABIWrapper(b bool)               { f.flags.set(funcABIWrapper, b) }
func (f *Func) SetNeedctxt(b bool)                 { f.flags.set(funcNeedctxt, b) }
func (f *Func) SetHasDefer(b bool)                 { f.flags.set(funcHasDefer, b) }
func (f *Func) SetNilCheckDisabled(b bool)         { f.flags.set(funcNilCheckDisabled, b) }
func (f *Func) SetInlinabilityChecked(b bool)      { f.flags.set(funcInlinabilityChecked, b) }
func (f *Func) SetNeverReturns(b bool)             { f.flags.set(funcNeverReturns, b) }
func (f *Func) SetOpenCodedDeferDisallowed(b bool) { f.flags.set(funcOpenCodedDeferDisallowed, b) }
func (f *Func) SetClosureResultsLost(b bool)       { f.flags.set(funcClosureResultsLost, b) }
func (f *Func) SetIsPackageInit(b bool)            { f.flags.set(funcPackageInit, b) }

func (f *Func) SetWBPos(gd *base.Invocation, pos src.XPos) {
	if gd.Debug.WB != 0 {
		gd.WarnfAt(pos, "write barrier")
	}
	if !f.WBPos.IsKnown() {
		f.WBPos = pos
	}
}

// IsClosure reports whether f is a function literal that captures at least one value.
func (f *Func) IsClosure() bool {
	if f.OClosure == nil {
		return false
	}
	return len(f.ClosureVars) > 0
}

// FuncName returns the name (without the package) of the function f.
func FuncName(f *Func) string {
	if f == nil || f.Nname == nil {
		return "<nil>"
	}
	return f.Sym().Name
}

// PkgFuncName returns the name of the function referenced by f, with package
// prepended.
//
// This differs from the compiler's internal convention where local functions
// lack a package. This is primarily useful when the ultimate consumer of this
// is a human looking at message.
func PkgFuncName(f *Func) string {
	if f == nil || f.Nname == nil {
		return "<nil>"
	}
	s := f.Sym()
	pkg := s.Pkg
	if pkg == nil {
		return "<nil>." + s.Name
	}
	return pkg.Path + "." + s.Name
}

// LinkFuncName returns the name of the function f, as it will appear in the
// symbol table of the final linked binary.
func LinkFuncName(f *Func) string {
	if f == nil || f.Nname == nil {
		return "<nil>"
	}
	s := f.Sym()
	pkg := s.Pkg

	return objabi.PathToPrefix(pkg.Path) + "." + s.Name
}

// ParseLinkFuncName parsers a symbol name (as returned from LinkFuncName) back
// to the package path and local symbol name.
func ParseLinkFuncName(name string) (pkg, sym string, err error) {
	pkg, sym = splitPkg(name)
	if pkg == "" {
		return "", "", fmt.Errorf("no package path in name")
	}

	pkg, err = objabi.PrefixToPath(pkg) // unescape
	if err != nil {
		return "", "", fmt.Errorf("malformed package path: %v", err)
	}

	return pkg, sym, nil
}

// Borrowed from x/mod.
func modPathOK(r rune) bool {
	if r < utf8.RuneSelf {
		return r == '-' || r == '.' || r == '_' || r == '~' ||
			'0' <= r && r <= '9' ||
			'A' <= r && r <= 'Z' ||
			'a' <= r && r <= 'z'
	}
	return false
}

func escapedImportPathOK(r rune) bool {
	return modPathOK(r) || r == '+' || r == '/' || r == '%'
}

// splitPkg splits the full linker symbol name into package and local symbol
// name.
func splitPkg(name string) (pkgpath, sym string) {
	// package-sym split is at first dot after last the / that comes before
	// any characters illegal in a package path.

	lastSlashIdx := 0
	for i, r := range name {
		// Catches cases like:
		// * example.foo[sync/atomic.Uint64].
		// * example%2ecom.foo[sync/atomic.Uint64].
		//
		// Note that name is still escaped; unescape occurs after splitPkg.
		if !escapedImportPathOK(r) {
			break
		}
		if r == '/' {
			lastSlashIdx = i
		}
	}
	for i := lastSlashIdx; i < len(name); i++ {
		r := name[i]
		if r == '.' {
			return name[:i], name[i+1:]
		}
	}

	return "", name
}

func CurFunc(gd *base.Invocation) *Func {
	if gd.CurFunc == nil {
		return nil
	}
	return gd.CurFunc.(*Func)
}

// WithFunc invokes do with CurFunc and base.Pos set to curfn and
// curfn.Pos(), respectively, and then restores their previous values
// before returning.
func WithFunc(gd *base.Invocation, curfn *Func, do func()) {
	oldfn, oldpos := CurFunc(gd), gd.Pos
	defer func() { gd.CurFunc, gd.Pos = oldfn, oldpos }()

	gd.CurFunc, gd.Pos = curfn, curfn.Pos()
	do()
}

func FuncSymName(s *types.Sym) string {
	return s.Name + "·f"
}

// ClosureDebugRuntimeCheck applies boilerplate checks for debug flags
// and compiling runtime.
func ClosureDebugRuntimeCheck(gd *base.Invocation, clo *ClosureExpr) {
	if gd.Debug.Closure > 0 {
		if clo.Esc() == EscHeap {
			gd.WarnfAt(clo.Pos(), "heap closure, captured vars = %v", clo.Func.ClosureVars)
		} else {
			gd.WarnfAt(clo.Pos(), "stack closure, captured vars = %v", clo.Func.ClosureVars)
		}
	}
	if gd.Flag.CompilingRuntime && clo.Esc() == EscHeap && !clo.IsGoWrap {
		gd.ErrorfAt(clo.Pos(), 0, "heap-allocated closure %s, not allowed in runtime", FuncName(clo.Func))
	}
}

// closureName generates a new unique name for a closure within outerfn at pos.
// gen is an optional counter for the closure name. If it is 0, the counter
// will be computed based on outerfn.
//
// (gd.GlobClosgen plays the role of stock's globClosgen package-level var,
// but lives on Invocation so multiple compile invocations in one process
// don't share the closure-name counter.)
func closureName(gd *base.Invocation, outerfn *Func, pos src.XPos, why Op, gen int) *types.Sym {
	pkg := types.LocalPkg(gd)
	outer := "glob."
	var suffix string = "."
	switch why {
	default:
		gd.FatalfAt(pos, "closureName: bad Op: %v", why)
	case OCLOSURE:
		if outerfn.OClosure == nil {
			suffix = ".func"
		}
	case ORANGE:
		suffix = "-range"
	case OGO:
		suffix = ".gowrap"
	case ODEFER:
		suffix = ".deferwrap"
	}

	// There may be multiple functions named "_". In those
	// cases, we can't use their individual Closgens as it
	// would lead to name clashes.
	if !IsBlank(outerfn.Nname) {
		pkg = outerfn.Sym().Pkg
		outer = FuncName(outerfn)
	}

	// If this closure was created due to inlining, find the original
	// outer function's name for the closure (#60324).
	var inlHash string
	if inlIndex := gd.Ctxt.InnermostPos(pos).Base().InliningIndex(); inlIndex >= 0 {
		// The compiler doesn't like multiple symbols with the same
		// name. We make a unique suffix temporarily for the
		// compiler, and strip it during object file writing, so
		// it will not be the linker symbol name. For linking,
		// we use a content hash to disambiguate instead.
		// We choose the suffix as a hash of the inline call stack.
		h := hash.New32()
		fmt.Fprint(h, inlIndex)
		gd.Ctxt.InlTree.AllParents(inlIndex, func(call obj.InlinedCall) {
			if call.Parent >= 0 {
				fmt.Fprint(h, " ", call.Parent)
			}
		})
		inlHash = base64.StdEncoding.EncodeToString(h.Sum(nil)[:8])

		outer = gd.Ctxt.InlTree.InlinedFuncName(inlIndex)
		if pkgPath := gd.Ctxt.InlTree.InlinedFuncPkg(inlIndex); pkgPath != "" {
			pkg = types.NewPkg(gd, pkgPath, "")
		}
	}

	if gen == 0 {
		p := &gd.GlobClosgen
		if !IsBlank(outerfn.Nname) {
			switch why {
			case OCLOSURE:
				p = &outerfn.funcLitGen
			case ORANGE:
				p = &outerfn.rangeLitGen
			default:
				p = &outerfn.goDeferGen
			}
		}
		*p++
		gen = int(*p)
	}

	name := fmt.Sprintf("%s%s%d", outer, suffix, gen)
	if inlHash != "" {
		// Attach the inline hash (see the comment above).
		// If it already has a hash, trim it, so we don't include
		// two hashes for nested closures. The new hash should be
		// enough to disambiguate.
		name = obj.TrimInlineHash(name) + "#" + inlHash + "#"
	}

	return pkg.Lookup(name)
}

// NewClosureFunc creates a new Func to represent a function literal
// with the given type.
//
// fpos the position used for the underlying ODCLFUNC and ONAME,
// whereas cpos is the position used for the OCLOSURE. They're
// separate because in the presence of inlining, the OCLOSURE node
// should have an inline-adjusted position, whereas the ODCLFUNC and
// ONAME must not.
//
// outerfn is the enclosing function. The returned function is
// appending to pkg.Funcs.
//
// why is the reason we're generating this Func. It can be OCLOSURE
// (for a normal function literal) or OGO or ODEFER (for wrapping a
// call expression that has parameters or results).
//
// gen is an optional counter for the closure name. If it is 0,
// the counter will be computed based on outerfn.
func NewClosureFunc(gd *base.Invocation, fpos, cpos src.XPos, why Op, typ *types.Type, outerfn *Func, pkg *Package, gen int) *Func {
	if outerfn == nil {
		gd.FatalfAt(fpos, "outerfn is nil")
	}

	fn := NewFunc(gd, fpos, fpos, closureName(gd, outerfn, cpos, why, gen), typ)
	fn.SetDupok(outerfn.Dupok()) // if the outer function is dupok, so is the closure

	fn.Linksym().Set(obj.AttrContentAddressable, true)

	clo := &ClosureExpr{Func: fn}
	clo.op = OCLOSURE
	clo.pos = cpos
	clo.SetType(typ)
	clo.SetTypecheck(1)
	if why == ORANGE {
		clo.Func.RangeParent = outerfn
		if outerfn.OClosure != nil && outerfn.OClosure.Func.RangeParent != nil {
			clo.Func.RangeParent = outerfn.OClosure.Func.RangeParent
		}
	}
	fn.OClosure = clo

	fn.Nname.Defn = fn
	pkg.Funcs = append(pkg.Funcs, fn)
	fn.ClosureParent = outerfn

	return fn
}

// IsFuncPCIntrinsic returns whether n is a direct call of internal/abi.FuncPCABIxxx functions.
func IsFuncPCIntrinsic(n *CallExpr) bool {
	if n.Op() != OCALLFUNC || n.Fun.Op() != ONAME {
		return false
	}
	fn := n.Fun.(*Name).Sym()
	return (fn.Name == "FuncPCABI0" || fn.Name == "FuncPCABIInternal") &&
		fn.Pkg.Path == "internal/abi"
}

// IsIfaceOfFunc inspects whether n is an interface conversion from a direct
// reference of a func. If so, it returns referenced Func; otherwise nil.
//
// This is only usable before walk.walkConvertInterface, which converts to an
// OMAKEFACE.
func IsIfaceOfFunc(n Node) *Func {
	if n, ok := n.(*ConvExpr); ok && n.Op() == OCONVIFACE {
		if name, ok := n.X.(*Name); ok && name.Op() == ONAME && name.Class == PFUNC {
			return name.Func
		}
	}
	return nil
}

// FuncPC returns a uintptr-typed expression that evaluates to the PC of a
// function as uintptr, as returned by internal/abi.FuncPC{ABI0,ABIInternal}.
//
// n should be a Node of an interface type, as is passed to
// internal/abi.FuncPC{ABI0,ABIInternal}.
//
// TODO(prattmic): Since n is simply an interface{} there is no assertion that
// it is actually a function at all. Perhaps we should emit a runtime type
// assertion?
func FuncPC(gd *base.Invocation, pos src.XPos, n Node, wantABI obj.ABI) Node {
	if !n.Type().IsInterface() {
		gd.ErrorfAt(pos, 0, "internal/abi.FuncPC%s expects an interface value, got %v", wantABI, n.Type())
	}

	if fn := IsIfaceOfFunc(n); fn != nil {
		name := fn.Nname
		abi := fn.ABI
		if abi != wantABI && !(buildcfg.GOARCH == "wasm" && buildcfg.GOWASM.GC) { // GOWASM=gc has no assembly, so no ABI0
			gd.ErrorfAt(pos, 0, "internal/abi.FuncPC%s expects an %v function, %s is defined as %v", wantABI, wantABI, name.Sym().Name, abi)
		}
		var e Node = NewLinksymExpr(gd, pos, name.LinksymABI(abi), types.Types[types.TUINTPTR])
		e = NewAddrExpr(gd, pos, e)
		e.SetType(types.Types[types.TUINTPTR].PtrTo())
		e = NewConvExpr(gd, pos, OCONVNOP, types.Types[types.TUINTPTR], e)
		e.SetTypecheck(1)
		return e
	}
	// fn is not a defined function. It must be ABIInternal.
	// Read the address from func value, i.e. *(*uintptr)(idata(fn)).
	if wantABI != obj.ABIInternal {
		gd.ErrorfAt(pos, 0, "internal/abi.FuncPC%s does not accept func expression, which is ABIInternal", wantABI)
	}
	// gd fat-interface: route OIDATA through an unsafe.Pointer OCONVNOP so
	// the emitted shape is not *(*uintptr)(OIDATA(n)). ssagen's ODEREF
	// handler treats that exact shape as an inline-payload extraction (see
	// ir.ODEREF in ssagen.ssa.expr). For FuncPC the iface holds a func
	// value in the data word, and the correct read is a plain pointer
	// dereference of iface.data — not an inline extraction.
	var e Node = NewUnaryExpr(gd, pos, OIDATA, n)
	e.SetType(types.Types[types.TUNSAFEPTR])
	e.SetTypecheck(1)
	e = NewConvExpr(gd, pos, OCONVNOP, types.Types[types.TUINTPTR].PtrTo(), e)
	e.SetTypecheck(1)
	e = NewStarExpr(gd, pos, e)
	e.SetType(types.Types[types.TUINTPTR])
	e.SetTypecheck(1)
	return e
}

// DeclareParams creates Names for all of the parameters in fn's
// signature and adds them to fn.Dcl.
//
// If setNname is true, then it also sets types.Field.Nname for each
// parameter.
//
// gd Phase G: synthesised .outBufK params (see typecheck.IsOutBufParam)
// sit in Dcl in the standard [params..., results...] position — i.e.
// they appear AT THE END OF params, matching the signature's
// sig.RecvParams() order. This keeps the Dcl offsets that downstream
// passes compute from sig.NumRecvs()+sig.NumParams() (e.g. the inline
// reader's retvars slice) correct.
//
// The noder's addLocal sync stream still expects only user locals, so
// the noder's declareParams filters outBufs out of its addLocal loop
// (see reader.go:declareParams). That filter keeps r.locals indexed
// consistently with the body bitstream the writer produced.
func (fn *Func) DeclareParams(gd *base.Invocation, setNname bool) {
	if fn.Dcl != nil {
		gd.FatalfAt(fn.Pos(), "%v already has Dcl", fn)
	}

	declareParams := func(dst []*Name, params []*types.Field, ctxt Class, prefix string, offset int) {
		for i, param := range params {
			sym := param.Sym
			if sym == nil || sym.IsBlank() {
				sym = fn.Sym().Pkg.LookupNum(prefix, i)
			}

			// gd Phase G: synthesised outBuf fields carry
			// src.NoXPos because NewSignature constructs them
			// without a function context. The inliner's inlPos
			// walks every Dcl's position and can't handle a nil
			// PosBase, so substitute the enclosing function's
			// position for outBuf Names.
			pos := param.Pos
			if param.IsOutBufParam() {
				pos = fn.Pos()
			}

			name := NewNameAt(gd, pos, sym, param.Type)
			name.Class = ctxt
			name.Curfn = fn
			dst[offset+i] = name

			if setNname {
				param.Nname = name
			}
		}
	}

	sig := fn.Type()
	params := sig.RecvParams()
	results := sig.Results()

	fn.Dcl = make([]*Name, len(params)+len(results))
	declareParams(fn.Dcl, params, PPARAM, "~p", 0)
	declareParams(fn.Dcl, results, PPARAMOUT, "~r", len(params))
}

// ContainsClosure reports whether c is a closure contained within f.
func ContainsClosure(f, c *Func) bool {
	// Common cases.
	if f == c || c.OClosure == nil {
		return false
	}

	for p := c.ClosureParent; p != nil; p = p.ClosureParent {
		if p == f {
			return true
		}
	}
	return false
}

// A ParamShare is what a function does with a parameter, for which
// goroutines reach what it points to (Func.ParamShares). The numbers of
// dereferences are as in the escape tags, plus one: zero is none.
// A MixLink is one of ParamShare.MixLinks.
type MixLink struct {
	Key string
	// Arg is the parameter's place among the arguments of the call
	// of that class, or MixRecv if it is the receiver.
	Arg  uint8
	Into uint16
	Bad  bool
}

// MixRecv is MixLink.Arg for the receiver of a method of an interface.
const MixRecv = 255

type ParamShare struct {
	// Share is the least number of dereferences of the parameter that
	// give what flows to where another goroutine may reach it.
	Share uint8
	// ShareTyped says, of a parameter that is not shared itself
	// (Share > 1), that only values of one type are shared of what
	// it leads to: the type of the field that ShareField leads to
	// from the parameter's type, by the index of a field at each
	// step, through pointers and elements (escape's typed.go). What
	// is stored beside such a value is not shared by this.
	// ShareType and ShareAny are for the function's own batch.
	ShareTyped bool
	ShareField []uint8
	ShareType  *types.Type
	ShareAny   bool
	// Via has bit k set if the parameter, dereferenced ViaDerefs-1
	// times or more, is stored in what the function's k'th parameter
	// (the receiver first) points to: it is then where that is.
	Via       uint16
	ViaDerefs uint8
	// ViaDirect says that the parameter's own value is what is
	// stored, as a field or an element of the object that the other
	// parameter points to, and nothing else of it anywhere that the
	// store says (escape's typed.go). ViaLoose is for the function's
	// own batch: some store is not so.
	ViaDirect bool
	ViaLoose  bool
	// Results has bit i set if the parameter flows to the function's
	// i'th result, when the escape tag may not say it.
	Results uint8
	// Heap is the least number of dereferences of the parameter that
	// give what must be in the heap for another reason than a store
	// through a parameter (Via): what is only stored through one
	// lives as long as what that one points to.
	Heap uint8
	// Links are the functions that are only known when the program
	// runs to which the parameter is passed, or what it points to:
	// another goroutine reaches it if one of them shares its argument,
	// which the linker knows (sharelink.go).
	Links []ShareLink
	// Deep has bit k set if the parameter, dereferenced DeepDerefs-1
	// times or more, is stored in an object that is reached from the
	// function's k'th parameter (the receiver first), and nobody
	// knows which: it is shared unless every object that the k'th
	// argument reaches is local.
	Deep       uint16
	DeepDerefs uint8
	// StoreLinks are the functions that are only known when the
	// program runs to which the parameter is passed and that matter
	// only for what they store in what it reaches: its receivers.
	// (Those of Links matter for that too.)
	StoreLinks []ShareLink
	// MixLinks are the functions that are only known when the program
	// runs to which the parameter is passed with others: if a function
	// of that class stores one of its arguments in what another
	// reaches (the class's word says), the parameter is stored in what
	// the parameters of Into reach, or, with Bad, where nobody knows.
	MixLinks []MixLink
	// MixGroups are those classes too, for what the parameter
	// reaches: if a function of the class stores any argument in what
	// another reaches, what the parameter reaches may have gained
	// what the parameters of Into reach.
	MixGroups []MixLink
	// LinksFull is set, while the function is analysed, when there
	// were more links than a parameter may have: it is shared then.
	LinksFull bool
	// StoreTypes are the types of the memory that the function may
	// store a pointer in, of what is reached from the parameter: what
	// the parameter's bit says is local (escape's storeset.go). If
	// StoreKnown is false, any type.
	StoreKnown bool
	StoreTypes []*types.Type
}
