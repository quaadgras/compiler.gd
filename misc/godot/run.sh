#!/bin/bash
# run.sh [dir]: build the program of dir (default: test, which calls C and
# is called by it) for GOOS=godot as an object, link it with gohost_posix.c
# (and the directory's C files) and run it, on this machine.
#
# GOARCH is amd64 or arm64 (default: this machine's). CC is the C compiler
# (default: clang), which has to compile for GOARCH, and RUN what runs the
# program, if this machine does not (qemu-aarch64, say).
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
dir=$(cd "${1:-$here/test}" && pwd)
out=${GODOT_OUT:-${TMPDIR:-/tmp}/gohost}
mkdir -p "$out"
(cd "$dir" && GOOS=godot "$root/bin/go" build -o "$out/program.o" .)
shopt -s nullglob
${CC:-clang} -O1 -o "$out/program" "$out/program.o" "$dir"/*.c "$here/gohost_posix.c" -lpthread -lm
exec $RUN "$out/program"
