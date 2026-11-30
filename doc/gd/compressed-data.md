# Compressed data: the linker's `-zdata`

`go build -ldflags=-zdata` compresses the data of a program, read-only
(`.rodata`, `.gopclntab`, `.go.type`, `.go.func`) and writable
(`.noptrdata`, `.data`), in the executable file. The program decompresses
it when it starts. The code is left as it is: nothing that was written is
executed, which antivirus software and hardened systems dislike, and code
stays pages of the file. With `-s -w` too it is for a release of a large
program of C's or C++'s:

| | file | with `-zdata` |
|---|---|---|
| Godot's release template (`-s -w`) | 203.8 MB | 147.5 MB |
| `cmd/go` (`-s -w`) | 88.6 MB | 67.5 MB |
| hello, with net/http and html/template (`-s -w`) | 9.9 MB | 6.5 MB |

What it costs:

- Time to start: `go version` (about 37 MB of data, 32 processors) 23 ms, and
  110 ms confined to one processor. The machine was not idle.
- Memory: read-only data is private memory rather than pages of the file
  that can be dropped and read again, whether it is used or not (`go
  version`: 61 MB rather than 41).
- The sections are `SHT_NOBITS`, so tools that read the function table or
  types of the file (`go tool objdump`) fail or find nothing. Symbols, DWARF, `go version -m` and
  the build id are as they were, and debuggers of a running program work.
- The linker takes longer: 4 s for Godot's 68 MB, on 32 processors.

It is for linux/amd64 and linux/arm64, executables that are static, not
position-independent, and linked internally; the linker refuses
others. (What others need: the relocations a loader applies to data would
have to be taken out of its tables and applied after decompression.)

## How

`cmd/link/internal/ld/zdata.go` rewrites the finished ELF file. The
read-only segment has no bytes in the file and is mapped writable. The
writable one has what `.go.buildinfo` and `.go.fipsinfo`, at its beginning,
need. A segment that is added, at the first multiple of 64 kB at or after
`runtime.end`, has a header, a table of chunks (of up to 4 MB, each compressed on
its own, or stored if that saves less than an eighth), the ranges to make
read-only, and the chunks.

The entry point is `_rt0_GOARCH_linux_zdata` rather than
`_rt0_GOARCH_linux` (so a program without `-zdata` has none of this), which
calls `zdataStart`, `zdataWork` and `zdataFinish` (`runtime/zdata_linux.go`)
first. When they run there is no data with an initial value, no g, no
thread-local storage and no signal handler: they are nosplit, use no
table and no string, and have no write barriers. The memory they need
is in `.noptrbss`. With more than 2 MB of data they make up to 7 threads,
with clone, which share the chunks and end before the program starts;
if clone fails there are fewer. Then `mprotect` makes read-only data
read-only and the segment is unmapped.

## The format

LZ77 and Huffman codes, described in `runtime/zdata.go`. What is
particular to data of programs: literals have a code for each position
modulo 4 where that is shorter, and the low 4 bits of an offset have a
code. The encoder (`cmd/link/internal/zdata`) has a binary-tree match finder
and a parse that is optimal by the statistics of the block; on Godot's
data it is within 3% of zstd -19. The decoder is in `runtime` and, for
the linker to check what it wrote, in `cmd/link/internal/zdata`; a test
keeps them the same.
