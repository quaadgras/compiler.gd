#!/bin/sh
# run.sh <name> <go package dir or file> [args]: builds a Go program for
# GOOS=godot GOARCH=thasm with this tree's go command, translates it
# (cmd/thasm) and runs it in the stand-in engine (thimble.c with the
# functions of its tests, in place of an engine's), which is built with cc.
#
# The engine is arm64's, for macOS: THIMBLE_SSH is a machine that is one
# (ssh's name for it), where the engine is built and run in THIMBLE_DIR
# (thimble, in its home), if this one is not.
#
# THASM_SET is an engine's set of gadgets (thasm -set), which is assembled
# once: the program then has only the gadgets it lacks. THASM_GCFLAGS are
# the compiler's flags, and THASM_OUT is where the files are made.
set -e
name=$1; src=$2; shift 2
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
out=${THASM_OUT:-${TMPDIR:-/tmp}/thimble}
dir=${THIMBLE_DIR:-thimble}
mkdir -p "$out"
(cd "$root/src" && GOTOOLCHAIN=local "$root/bin/go" build -o "$out/thasm" cmd/thasm)
(cd "$(dirname "$src")" && GOTOOLCHAIN=local GOOS=godot GOARCH=thasm GOARM64=v8.1 "$root/bin/go" build ${THASM_GCFLAGS:+-gcflags="$THASM_GCFLAGS"} -ldflags="-T 0x8000001000" -o "$out/$name.elf" "$(basename "$src")")
"$out/thasm" "$out/$name.elf" "$out/$name.thasm" "$out/$name.S"
on() {
	if [ -n "$THIMBLE_SSH" ]; then ssh "$THIMBLE_SSH" "$1"; else sh -c "$1"; fi
}
on "mkdir -p $dir"
set=
if [ -n "$THASM_SET" ]; then
	sum=$(cksum < "$THASM_SET.S" | cut -d' ' -f1)
	set="set_$sum.o"
	on "test -f $dir/$set" || on "cd $dir && cat > set_$sum.S && cc -c -o $set set_$sum.S && rm set_$sum.S" < "$THASM_SET.S"
fi
tar cf - -C "$out" "$name.thasm" "$name.S" -C "$here" thimble.c entry.S direct.inc | on "cd $dir && tar xf - && cc -O2 -o thimble_$name thimble.c entry.S $name.S $set && THIMBLE_VERBOSE=\$THIMBLE_VERBOSE ./thimble_$name $name.thasm $*"
