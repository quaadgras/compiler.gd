// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

// The typed syntax tree. The parser checks and types every expression,
// making C's implicit conversions explicit (cast nodes), decaying arrays
// and functions, and folding constants, so that generating Go needs no
// more of C's rules.

type pos struct {
	file string
	line int
}

type expr interface {
	ty() *ctype
	at() pos
}

type node struct {
	t *ctype
	p pos
}

func (n *node) ty() *ctype { return n.t }
func (n *node) at() pos    { return n.p }

type (
	// An integer or pointer constant (a null pointer is 0).
	intConst struct {
		node
		v int64
	}
	floatConst struct {
		node
		v float64
	}
	// A complex constant (from GNU's imaginary constants).
	complexConst struct {
		node
		re, im float64
	}
	// A string literal: an array (t) of its elements, data the bytes.
	strLit struct {
		node
		data string
	}
	// A variable or function.
	varRef struct {
		node
		sym *symbol
	}
	// -x, ~x, !x (op "!" gives int)
	unary struct {
		node
		op string
		x  expr
	}
	// &x: x is an lvalue (or a function).
	addrOf struct {
		node
		x expr
	}
	// *x: x is a pointer; an lvalue.
	deref struct {
		node
		x expr
	}
	// x op y, after the usual arithmetic conversions; for pointer
	// arithmetic, x is the pointer and y an integer (or both pointers,
	// for -); comparisons give int; "," and "&&", "||".
	binary struct {
		node
		op   string
		x, y expr
	}
	// x = y (op "="), or x op= y: computed in ct, then converted to x's type.
	assign struct {
		node
		op   string
		x, y expr
		ct   *ctype
	}
	// ++x, x++, --x, x--.
	incDec struct {
		node
		op   string // "++" or "--"
		post bool
		x    expr
	}
	cond struct {
		node
		c, x, y expr
	}
	call struct {
		node
		fn   expr // a function designator or a pointer to a function
		ft   *funcType
		args []expr // converted to the parameters' types
	}
	// x.f (x an lvalue or a struct value) or, after the parser's rewrite,
	// (*p).f for p->f.
	member struct {
		node
		x expr
		f *field
	}
	// A conversion to t.
	cast struct {
		node
		x expr
	}
	// An array's (or function's) value as a pointer to its first element.
	decay struct {
		node
		x expr
	}
	// (T){...}: an unnamed object; an lvalue.
	compoundLit struct {
		node
		sym *symbol
	}
	// ({ ... }): the value of the last expression statement, if any.
	stmtExpr struct {
		node
		body *block
		last expr
	}
	// sizeof of a variable length array: computed at run time.
	vlaSizeof struct {
		node
		of *ctype
	}
	// __builtin_va_start(ap), _arg(ap, T) (t is T), _end(ap), _copy(d, s).
	vaOp struct {
		node
		op  string
		ap  expr
		src expr
	}
	// Statements, then x: the lengths of variable length array types
	// that an expression names (sizeof(int[n])).
	seqExpr struct {
		node
		pre []stmt
		x   expr
	}
	// &&l: a label's address, GNU's.
	labelAddr struct {
		node
		l *label
	}
	// A Go expression the generator made: in an expression it builds.
	goVal struct {
		node
		code string
	}
	// A call of a built-in function, cmd/cc's own.
	builtinCall struct {
		node
		name string
		args []expr
	}
)

// An initializer, flattened: the stores it makes into its object.
type initItem struct {
	off  int64
	t    *ctype
	f    *field     // a bit-field, if it stores one
	x    expr       // a scalar, struct value, or string literal for an array
	zero bool       // zero t's bytes at off first (a union member's padding)
	in   *initUnion // the union that it is in a member of, or nil
}

// An initUnion is a union that keeps its pointers in a value of its own
// (types.go's unionPtr), and the member with pointers that an initializer
// initializes: that member is in the value, and may be more than the
// union's own bytes, so an item's offset alone does not say what it is of.
type initUnion struct {
	off int64 // in the object
	rec *record
	f   *field
	in  *initUnion // the union that this one is in a member of, or nil
}

type initializer struct {
	items  []initItem
	scalar expr // for a scalar not in memory
}

type storage uint8

const (
	sAuto storage = iota
	sStatic
	sExtern
	sTypedef
	sRegister
)

type symKind uint8

const (
	symVar symKind = iota
	symFunc
	symTypedef
	symEnumConst
	symNamespace // C++
	symField     // C++: a class's non-static data member, in its scope
	symTemplate  // C++: a class, alias or variable template
	symPack      // C++: a template parameter pack, with its arguments
)

type symbol struct {
	name      string
	kind      symKind
	t         *ctype
	storage   storage
	global    bool // file scope, or static storage duration
	linkage   byte // 'e' external, 'i' internal, 0 none
	tls       bool
	addr      bool // its address is taken: in memory
	init      *initializer
	val       int64 // symEnumConst; a constexpr's value
	constx    bool  // constexpr
	constFn   bool  // C++: a constexpr function (consteval.go)
	always    bool  // __attribute__((always_inline)): Go's go:alwaysinline
	cval      expr  // a constexpr's (folded) value
	defined   bool
	fn        *funcDecl
	goName    string
	p         pos
	used      bool
	refs      int       // how often its value is named, but in what is constant
	tableRefs int       // and in goto *t[i]
	uses      []*symbol // what a function of a header of intrinsics uses (useFunc)
	isParam   bool
	weak      bool    // __attribute__((weak)): null if not defined
	vt        *vtInfo // C++: the table of virtual functions that it is (cxxvirt.go)
	cleanup   *symbol // __attribute__((cleanup(f))): f(&it) when its block is left
	nested    bool    // GNU's nested function
	vlaSize   string  // the Go temp with a VLA's size in bytes
	copied    uint8   // a local array of bytes: 1 if memcpy copies to it, 2 if from it (saveArray)
	stepped   bool    // a pointer that is given a sum of a pointer and an integer (soft.go)
	allocSize int64   // more than its type\'s size: a flexible array member\'s initializer

	// C++ (cxx.go). A symbol with C++ linkage has its mangled name as
	// name, and its name in the source as src.
	src     string
	next    *symbol // the next function of its overload set
	sc      *scope  // the scope it is declared in
	ns      *scope  // symNamespace: the namespace
	cLink   bool    // extern "C"
	comdat  bool    // inline: each unit that uses it defines it
	tagName bool    // a class or enumeration's name, as a type name
	ctor    expr    // a class object's construction, after its (C) initializer
	dtor    stmt    // its destruction, when its block is left

	explicit  bool       // a constructor or conversion function declared explicit
	implicit  bool       // a member function the class declares implicitly, or = default
	deleted   bool       // = delete
	trivial   bool       // an implicit member that does nothing, or copies bytes: never called
	virtual   bool       // a virtual member function
	keyOf     *classInfo // the class whose key function it is
	pure      bool       // = 0
	noCopy    bool       // a parameter of class type that is the caller's object, not a copy
	nrvo      bool       // a local that is the function's result: in the caller's memory
	funcNamed bool       // __func__, once the function names it: an object of the unit
	inExpr    bool       // declared inside an expression: the length of a variably modified type

	extended []*symbol // the temporaries whose lifetime a reference's declaration extends
	once     stmt      // a static local's initialization, the first time its declaration is reached

	// Templates (cxxtmpl.go).
	tmpl        *template // the template it is (symTemplate; a function template, in its overload set)
	instOf      *template // a class template's name within its own instance
	inst        *tinst    // the instance it is
	pack        []targ    // symPack
	packSyms    []*symbol // symPack: a function parameter pack's parameters
	isParamPack bool
	depVal      bool // a value parameter's placeholder, in a pattern
	depParam    int
	late        *lateFunc // its body, not parsed until it is used
	lateSc      *scope    // the scope late is parsed in, if not its own
	synth       func()    // makes its (implicit) definition, when it is used
	queued      bool
	owner       *funcDecl // a local's or parameter's function
	staticIn    *symbol   // a static local's function, and which of its statics it is: with the function's name, its name to every unit that has the function (units.go)
	staticN     int
	capInit     expr // a lambda's initialized capture: what initializes it

	friendOf *record // a function that only a friend declaration of the class declares: found by its arguments alone

	bind func(at pos) expr // a structured binding's name: what it stands for
}

type funcDecl struct {
	exprLabels bool // a label is in a statement expression

	// freeTemps are a function's temporaries of classes that a full
	// expression destroyed: the next temporary of the same class is one
	// of them (materializePR), so the frame has one variable for the
	// temporaries of a class that are never alive together.
	freeTemps []*symbol
	nstatic   int // its static locals so far
	sym       *symbol
	params    []*symbol
	body      *block
	locals    []*symbol
	labels    map[string]*label
	hasGoto   bool
	usesVA    bool
	inline    bool
	setjmps   int // calls of setjmp: their sites are 1...setjmps

	labelIDs   int
	addrLabels []*label // labels whose address is taken

	// C++: the return statements of a function that returns a class,
	// and the local each returns (nil if it is not one).
	rets    []*block
	retVars []*symbol
}

type label struct {
	id    int // its address's value, if taken (&&l)
	local int // GNU's local label: a number to tell it from others
	name  string
	used  bool
	p     pos
}

type stmt interface{}

type (
	block struct {
		list  []stmt
		scope bool // a compound statement of the source: what it declares is its own
	}
	exprStmt struct {
		x expr
	}
	declStmt struct {
		syms []*symbol // with their initializers
	}
	ifStmt struct {
		c         expr
		then, els stmt
	}
	whileStmt struct {
		c    expr
		body stmt
	}
	doStmt struct {
		body stmt
		c    expr
	}
	forStmt struct {
		init stmt // a declStmt or exprStmt, or nil
		c    expr // nil: forever
		post expr
		body stmt
	}
	switchStmt struct {
		x     expr
		body  stmt
		cases []*caseStmt
		dflt  *caseStmt
	}
	caseStmt struct {
		lo, hi int64 // the values it matches (hi: GNU's case ranges)
		dflt   bool
		body   stmt
		sw     *switchStmt
		id     int
	}
	breakStmt struct {
		label string // C2y: break label
	}
	continueStmt struct {
		label string
	}
	returnStmt struct {
		x expr
	}
	gotoStmt struct {
		l *label
		x expr // goto *x
	}
	// goto *p: not supported.
	labelStmt struct {
		l    *label
		body stmt
	}
	emptyStmt struct{}
	// GNU's nested function: defined here, a closure.
	nestedFuncStmt struct {
		f *funcDecl
	}
	// C2y's defer: body runs when the block is left.
	deferStmt struct {
		body stmt
	}
)

// A unit is a parsed translation unit.
type unit struct {
	file    string
	syms    []*symbol // file-scope variables and functions, in order
	funcs   []*funcDecl
	records []*ctype  // the struct and union types, in order of completion
	statics []*symbol // block-scope statics, and compound literals at file scope
	tags    map[string]*ctype
	scope   map[string]*symbol   // file scope: for cgo's names
	fenv    map[expr]fenvPragmas // operations under floating-point pragmas (fenv.go)

	viewValues map[string]bool // the unions that could be views that there are objects of (view.go)

	callInto map[*call]expr // C++: the object a call that returns a class constructs
}

// goName is a label's Go name, without its L_.
func (l *label) goName() string {
	if l.local > 0 {
		return goIdent(l.name) + "_" + itoa(int64(l.local))
	}
	return goIdent(l.name)
}
