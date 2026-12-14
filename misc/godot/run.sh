#!/bin/bash
# run.sh [dir]: build the program of dir (default: test, which calls C and
# is called by it) for GOOS=godot as an object, link it with gohost.cpp and noengine.c
# (and the directory's C files) and run it, on this machine.
#
# GOARCH is amd64 or arm64 (default: this machine's). CC and CXX are the
# compilers of C and C++ (default: clang and clang++), which have to compile
# for GOARCH, and RUN what runs the
# program, if this machine does not (qemu-aarch64, say).
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
dir=$(cd "${1:-$here/test}" && pwd)
out=${GODOT_OUT:-${TMPDIR:-/tmp}/gohost}
mkdir -p "$out"
(cd "$dir" && GOOS=godot "$root/bin/go" build -o "$out/program.o" .)
shopt -s nullglob
objs=()
for c in "$dir"/*.c "$here/noengine.c"; do
	${CC:-clang} -O1 -c -o "$out/$(basename "$c").o" "$c"
	objs+=("$out/$(basename "$c").o")
done
${CXX:-clang++} -O1 -std=c++17 -DGOHOST_MAIN -o "$out/program" "$out/program.o" "${objs[@]}" "$here/gohost.cpp" -lpthread -lm
exec $RUN "$out/program"
