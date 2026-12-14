# compiler.gd

`gd` is a memory-safe compiler for C and Go source code. It allocates
aggressively on the stack. Intended to reduce GC-pressure and increase
security for real-time graphics software running on personal devices.

### What's different?

1. Interfaces include 16 bytes of inline storage (strings and slices both fit).
2. Small string optimizations (stores 15 bytes without allocations or a hash).
3. Runtime escape-analysis for dynamic dispatch (closures and interfaces).
4. Return values (no escape) passed by reference can be allocated on the stack.
5. The entire compiler + standard library in a single self-contained binary.
6. Small wasm/js binaries, under 500kb for a fmt hello world, cgo supported.
7. Strict memory-safety checks on unsafe.Pointer usage and undefined behaviour.
8. Goroutine-collection and runtime race-analysis that prevent memory tearing.
9. Supports comma-seperated GOOS and GOARCH values for portable binaries.
10. Compile-time evaluation of pure function results.

### Does it work?

The language + standard library test suites pass on `amd64`, `arm64` & `js/wasm`.

### GOOS=godot

`GOOS=godot` compiles a Go program to run inside the [Godot](https://godotengine.org)
engine, with no operating system of its own: what it needs of one is seventeen
functions (`misc/godot/gohost.h`), and files, the network, name lookups, root
certificates and entropy come from the engine's own classes.

* `GOARCH=amd64` and `GOARCH=arm64` build an object file of the machine's own
  instructions for a C toolchain to link with the engine: ELF with
  `-buildmode=clang`, and COFF in Microsoft's calling convention with
  `-buildmode=msvc` (`amd64` only).
* `GOARCH=thasm` builds a program for a small interpreter in the engine, for
  platforms that refuse new machine code, such as iOS.
* `misc/godot/gohost.cpp` is those seventeen functions from the C and C++
  standards alone (POSIX threads where the C library has them, `std::thread`
  where it does not), so there is nothing in it to port to a new platform.

The runtime's tests for this pass on Linux and Windows, and as homebrew builds
under open-source emulators of the Nintendo Switch, Xbox Series and
PlayStation 5. Those are builds of the Go program and its host alone, with no
engine, made with community toolchains: no platform holder's SDK has been used.

### How? Why?

@Splizard, the project's director, developed an interest (after 10 years of Go)
in exploring what an alternative Go compiler could look like. Recent technology
has made an endeavour of this scale far more accessible. The resulting compiler
is intended to eventually support the https://graphics.gd project.

### Contributing

Contributions may be a better fit for the upstream `gc` compiler (https://go.dev). 
If you prefer to support *this* project,
[consider a sponsorship](https://github.com/sponsors/Splizard).
If you've run into a compiler bug and you've confirmed it's unique to `gd`, you
may open a PR to fix it; include an analysis of the issue + new tests. For larger
changes please don't open a PR unless we've coordinated on a discussion thread.
