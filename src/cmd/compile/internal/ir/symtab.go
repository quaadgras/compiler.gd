// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ir

import (
	"cmd/compile/internal/base"
	"cmd/compile/internal/types"
	"cmd/internal/obj"
)

// Syms returns gd's per-Invocation runtime-symbol table, lazy-
// initialised on first call. Was a package-level
// `var Syms symsStruct`; the LSym pointers are minted via
// gd.Ctxt.Lookup so they must be Ctxt-local. Concurrent host.Run
// invocations would otherwise have raced on InitConfig writes
// AND any compiler that read ir.Syms.X during its compile would
// see whichever invocation last wrote to it — emitting cross-
// invocation LSym references that the linker rejects.
func Syms(gd *base.Invocation) *SymsStruct {
	s, _ := gd.IrSyms.(*SymsStruct)
	if s == nil {
		s = &SymsStruct{}
		gd.IrSyms = s
	}
	return s
}

// SymsStruct collects the well-known runtime LSyms cached during
// ssagen.InitConfig. Public so tests and debug helpers can
// construct instances.
type SymsStruct struct {
	AssertE2I                 *obj.LSym
	AssertE2I2                *obj.LSym
	Asanread                  *obj.LSym
	Asanwrite                 *obj.LSym
	CgoCheckMemmove           *obj.LSym
	CgoCheckPtrWrite          *obj.LSym
	CheckPtrAlignment         *obj.LSym
	CheckPtrAlignmentC        *obj.LSym
	CheckPtrConvC             *obj.LSym
	C23ConvSoft               *obj.LSym
	CheckPtrArithmeticC       *obj.LSym
	CheckPtrArithmeticC1      *obj.LSym
	CheckPtrConvCLoad         *obj.LSym
	C23NewScalars             *obj.LSym
	C23NewValue               *obj.LSym
	C23PoolGet                *obj.LSym
	C23PoolPut                *obj.LSym
	CKeepArith                *obj.LSym
	CKeepConvLoad             *obj.LSym
	C23ByteStore              *obj.LSym
	C23PtrStore               *obj.LSym
	C23PtrStores              *obj.LSym
	CheckPtrStore             *obj.LSym
	CheckPtrAlignmentLoad     *obj.LSym
	C23Header                 *obj.LSym
	C23Run                    *obj.LSym
	CheckPtrView              *obj.LSym
	CheckPtrViewKept          *obj.LSym
	Deferproc                 *obj.LSym
	Deferprocat               *obj.LSym
	DeferprocStack            *obj.LSym
	Deferreturn               *obj.LSym
	Duffcopy                  *obj.LSym
	Duffzero                  *obj.LSym
	GCWriteBarrier            [8]*obj.LSym
	Goschedguarded            *obj.LSym
	Growslice                 *obj.LSym
	GrowsliceBuf              *obj.LSym
	GrowsliceBufNoAlias       *obj.LSym
	GrowsliceNoAlias          *obj.LSym
	MoveSlice                 *obj.LSym
	MoveSliceNoScan           *obj.LSym
	MoveSliceNoCap            *obj.LSym
	MoveSliceNoCapNoScan      *obj.LSym
	InterfaceSwitch           *obj.LSym
	MallocGC                  *obj.LSym
	MallocGCTiny              *obj.LSym
	MallocGCSmallNoScan       [8]*obj.LSym
	MallocGCSmallScanNoHeader [8]*obj.LSym
	Memmove                   *obj.LSym
	Memequal                  *obj.LSym
	Streqfast                 *obj.LSym
	Streqmixed                *obj.LSym // gd: arm64 leaf for OpStrEqFast
	SliceInlineString         *obj.LSym
	Msanread                  *obj.LSym
	Msanwrite                 *obj.LSym
	Msanmove                  *obj.LSym
	MaybeInPlace              *obj.LSym
	Newobject                 *obj.LSym
	Newproc                   *obj.LSym
	PanicBounds               *obj.LSym
	PanicExtend               *obj.LSym
	Panicdivide               *obj.LSym
	Panicshift                *obj.LSym
	PanicdottypeE             *obj.LSym
	PanicdottypeI             *obj.LSym
	Panicnildottype           *obj.LSym
	Panicoverflow             *obj.LSym
	PanicSimdImm              *obj.LSym
	Racefuncenter             *obj.LSym
	Racefuncexit              *obj.LSym
	Raceread                  *obj.LSym
	Racereadrange             *obj.LSym
	Racewrite                 *obj.LSym
	Racewriterange            *obj.LSym
	TypeAssert                *obj.LSym
	WBZero                    *obj.LSym
	WBMove                    *obj.LSym
	PublishPtr                *obj.LSym
	PublishMove               *obj.LSym
	ShareStore                *obj.LSym
	ShareUnlock               *obj.LSym
	ShareStore2               *obj.LSym
	ShareUnlock2              *obj.LSym
	ShareStoreSlice           *obj.LSym
	ShareStoreString          *obj.LSym
	ShareStoreIface           *obj.LSym
	ShareLoadSlice            *obj.LSym
	ShareLoadString           *obj.LSym
	ShareLoadIface            *obj.LSym
	ShareLoadMem              *obj.LSym
	ShareTypedmemmove         *obj.LSym
	TypedArrayClear           *obj.LSym
	IfaceStore                *obj.LSym
	StringLoad                *obj.LSym
	StringStore               *obj.LSym
	StringLoad16              *obj.LSym
	StringStore16             *obj.LSym
	CShadowFill81             *obj.LSym
	CShadowFill83             *obj.LSym
	StringAtomic              *obj.LSym
	SliceHdr                  *obj.LSym
	SliceStore                *obj.LSym
	SliceHdrNotInHeap         *obj.LSym
	ShareSeq                  *obj.LSym
	ShareSeqLoad              *obj.LSym
	SharePages                *obj.LSym
	ShareCheck                *obj.LSym
	// Wasm
	SigPanic             *obj.LSym
	Staticuint64s        *obj.LSym
	Typedmemmove         *obj.LSym
	Udiv                 *obj.LSym
	WriteBarrier         *obj.LSym
	Zerobase             *obj.LSym
	ZeroVal              *obj.LSym
	ARM64HasATOMICS      *obj.LSym
	ARMHasVFPv4          *obj.LSym
	Loong64HasLAMCAS     *obj.LSym
	Loong64HasLAM_BH     *obj.LSym
	Loong64HasDBAR_HINTS *obj.LSym
	Loong64HasLSX        *obj.LSym
	RISCV64HasZbb        *obj.LSym
	X86HasAVX            *obj.LSym
	X86HasFMA            *obj.LSym
	X86HasPOPCNT         *obj.LSym
	X86HasSSE41          *obj.LSym
	// Wasm
	WasmDiv *obj.LSym
	// Wasm
	WasmTruncS *obj.LSym
	// Wasm
	WasmTruncU *obj.LSym
}

// PkgsStruct collects the well-known pseudo-packages used throughout
// the compiler. Each Invocation has its own — Pkgs(gd) lazy-inits
// gd.IrPkgs on first call so the Pkg pointers are interned in gd's
// TypesPkgMap. Was a package-level `var Pkgs` that pinned process-
// global Pkg pointers.
type PkgsStruct struct {
	Go           *types.Pkg
	Itab         *types.Pkg
	Runtime      *types.Pkg
	InternalMaps *types.Pkg
	Coverage     *types.Pkg
}

// Pkgs returns gd's well-known-packages struct, lazy-initialised on
// first call. The fields are populated by gd.Main during Invocation
// startup; consumers should call Pkgs(gd) only after that init runs.
func Pkgs(gd *base.Invocation) *PkgsStruct {
	p, _ := gd.IrPkgs.(*PkgsStruct)
	if p == nil {
		p = &PkgsStruct{}
		gd.IrPkgs = p
	}
	return p
}
