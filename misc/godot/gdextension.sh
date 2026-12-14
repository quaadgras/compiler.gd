#!/bin/bash
# gdextension.sh dir graphics.gd out.so: build the graphics.gd program of
# dir for GOOS=godot and link it with gdhost.c, gohost.cpp (and gd.c, of the
# graphics.gd directory) into a GDExtension library, whose entry is
# gdhost_extension_init, for a Godot engine of this machine to load.
#
# (-d=checkptr=0: graphics.gd has conversions that the check refuses.
# Where the engine's C library is musl, its dlopen refuses the library's
# thread-local storage: run the engine with LD_PRELOAD=out.so.)
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
dir=$(cd "$1" && pwd)
gd=$(cd "$2" && pwd)
out=$3
obj=$(mktemp --suffix=.o)
trap 'rm -f "$obj"' EXIT
(cd "$dir" && GOOS=godot "$root/bin/go" build -gcflags=all=-d=checkptr=0 -o "$obj" .)
host=$(mktemp --suffix=.o)
trap 'rm -f "$obj" "$host"' EXIT
${CC:-clang} -c -fPIC -fvisibility=hidden -O2 -w -I "$gd" -o "$host" "$here/gdhost.c"
${CXX:-clang++} -shared -fPIC -fvisibility=hidden -O2 -w -std=c++17 -o "$out" "$host" "$here/gohost.cpp" "$obj" -lpthread -lm
