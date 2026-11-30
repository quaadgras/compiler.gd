// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import "testing"

func TestSinkLocals(t *testing.T) {
	const decl = "var t struct_S\n"
	for _, test := range []struct {
		name   string
		labels bool
		in     string
		moved  bool
		want   string
	}{
		{"used at once", false, "f(&t)\n", true, decl + "f(&t)\n"},
		{"after a return", false, "if a {\nreturn\n}\nf(&t)\n", true, "if a {\nreturn\n}\n" + decl + "f(&t)\n"},
		{"block", false, "if a {\ng()\nf(&t)\n}\n", true, "if a {\ng()\n" + decl + "f(&t)\n}\n"},
		{"two branches", false, "g()\nif a {\nf(&t)\n} else {\nh(&t)\n}\n", true, "g()\n" + decl + "if a {\nf(&t)\n} else {\nh(&t)\n}\n"},
		{"else if", false, "if a {\n} else if f(&t) {\n}\n", true, decl + "if a {\n} else if f(&t) {\n}\n"},
		{"case", false, "switch a {\ncase 1:\nf(&t)\ncase 2:\n}\n", true, "switch a {\ncase 1:\n" + decl + "f(&t)\ncase 2:\n}\n"},
		{"two cases", false, "g()\nswitch a {\ncase 1:\nf(&t)\ncase 2:\nh(&t)\n}\n", true, "g()\n" + decl + "switch a {\ncase 1:\nf(&t)\ncase 2:\nh(&t)\n}\n"},
		{"block in a case", false, "switch a {\ncase 1:\ng()\nif b {\nf(&t)\n}\n}\n", true, "switch a {\ncase 1:\ng()\nif b {\n" + decl + "f(&t)\n}\n}\n"},
		{"loop", false, "g()\nfor a {\nf(&t)\n}\n", true, "g()\n" + decl + "for a {\nf(&t)\n}\n"},
		{"block in a loop", false, "for a {\nif b {\nf(&t)\n}\n}\n", true, decl + "for a {\nif b {\nf(&t)\n}\n}\n"},
		{"return in a loop", false, "for a {\nif b {\nf(&t)\nreturn\n}\n}\n", true, "for a {\nif b {\n" + decl + "f(&t)\nreturn\n}\n}\n"},
		{"return in a loop that goes on", false, "for a {\nif b {\nf(&t)\nif c {\ncontinue\n}\nreturn\n}\n}\n", true, decl + "for a {\nif b {\nf(&t)\nif c {\ncontinue\n}\nreturn\n}\n}\n"},
		{"loop in a block that returns", false, "for a {\nif b {\nfor c {\nf(&t)\n}\nreturn\n}\n}\n", true, "for a {\nif b {\n" + decl + "for c {\nf(&t)\n}\nreturn\n}\n}\n"},
		{"function literal", false, "g(func() {\nif a {\nf(&t)\nreturn\n}\n})\n", true, decl + "g(func() {\nif a {\nf(&t)\nreturn\n}\n})\n"},
		{"a field's name", false, "x.t = y\nif a {\nf(&t)\n}\n", true, "x.t = y\nif a {\n" + decl + "f(&t)\n}\n"},
		{"labels", true, "L:\nif a {\nf(&t)\ngoto L\n}\n", false, "L:\nif a {\nf(&t)\ngoto L\n}\n"},
		{"labels, return", true, "L:\nif a {\ng()\nf(&t)\nreturn\n}\ngoto L\n", true, "L:\nif a {\n" + decl + "g()\nf(&t)\nreturn\n}\ngoto L\n"},
	} {
		locals, text := sinkLocals(decl, test.in, test.labels)
		if text != test.want || (locals == "") != test.moved {
			t.Errorf("%s: got %q at the top and\n%s\nwant\n%s", test.name, locals, text, test.want)
		}
	}
}
