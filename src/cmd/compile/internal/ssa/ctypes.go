// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ssa

import "cmd/compile/internal/types"

// ctypes gives a pointer to anything that C's code uses as a pointer of one
// type that type.
//
// A conversion of C's that is found to need no check is a copy of what it
// converts, a sum of a pointer and an integer, say, which is an
// unsafe.Pointer. Once the copies are gone the value is kept in a slot of
// the frame that the runtime knows no type of, and when the memory that it
// points to is claimed for another type the runtime has to take the pointer
// away (runtime's crepair.go), though it may be to bytes, which are over
// anything, or to what the memory is claimed for now.
//
// So this looks at such a value before the copies are gone. If all that is
// done with it is that it is converted to one type, checked, or made an
// integer, it is of the type.
func ctypes(f *Func) {
	if !f.Config.gd.CObjects {
		return
	}
	// (A few times: what a phi of a type is of is of the type.)
	for i := 0; i < 4 && ctypes1(f); i++ {
	}
}

func ctypes1(f *Func) (changed bool) {
	n := f.NumValues()
	of := make([]*types.Type, n) // the type that the value is used as
	no := make([]bool, n)        // it is used as something else too
	for _, b := range f.Blocks {
		for _, c := range b.ControlValues() {
			no[c.ID] = true
		}
		for _, v := range b.Values {
			for i, a := range v.Args {
				if !a.Type.IsUnsafePtr() {
					continue
				}
				switch v.Op {
				case OpCopy, OpPhi:
					if !v.Type.IsPtr() {
						no[a.ID] = true
						continue
					}
					switch t := of[a.ID]; {
					case t == nil:
						of[a.ID] = v.Type
					case t != v.Type:
						no[a.ID] = true
					}
				case OpC23Slow, OpConvert, OpNilCheck, OpIsNonNil:
				case OpEqPtr, OpNeqPtr:
				case OpLoad:
				case OpStore:
					if i == 1 {
						no[a.ID] = true // it is what is stored
					}
				default:
					no[a.ID] = true
				}
			}
		}
	}
	for _, b := range f.Blocks {
		for _, v := range b.Values {
			t := of[v.ID]
			if t == nil || no[v.ID] || t.Elem().Size() == 0 {
				continue
			}
			switch v.Op {
			case OpPhi, OpConvert, OpSelect0, OpSelectN, OpLoad:
				v.Type = t
				changed = true
			}
		}
	}
	return changed
}
