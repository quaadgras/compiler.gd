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

- Time to start, for `cmd/go` (`go version`), which has about 37 MB of data:

  | | without | with |
  |---|---|---|
  | Linux, 32 processors (not idle) | 17 ms | 40 ms; 127 ms confined to one |
  | macOS, M-series, 10 processors | 35 ms | 53 ms |
  | Windows, 8 processors | 84 ms | 130 ms |

- Memory: read-only data is private memory rather than pages of the file
  that can be dropped and read again, whether it is used or not (Linux:
  61 MB rather than 41; macOS: 85 rather than 42).
- Tools that read the function table or types of the file (`go tool
  objdump`) fail or find nothing. Symbols, DWARF, `go version -m` and
  the build id are as they were, and debuggers of a running program work.
- The linker takes longer: 4 s for Godot's 68 MB, on 32 processors.

It is for executables that are linked internally (so without cgo), for

- linux/amd64 and linux/arm64, static and not position-independent,
- windows/amd64, position-independent (the default) or not,
- darwin/amd64 and darwin/arm64, likewise.

The linker refuses others.

## How

`cmd/link/internal/ld/zdata*.go` rewrite the finished file:

- ELF: the read-only segment has no bytes in the file and is mapped writable. The
  writable one has what `.go.buildinfo` and `.go.fipsinfo`, at its beginning,
  need. A segment is added at the first multiple of 64 kB at or after
  `runtime.end`.
- PE: `.rdata` has no bytes in the file and is writable. `.data` has
  its beginning, with `.go.buildinfo`, `.go.fipsinfo` and the import address table.
  The section `.zdata` is added at the end, with a copy of the load configuration,
  which is in `.rdata` and the loader reads. `.reloc` is as long in memory as
  it was, since sections are contiguous there.
- Mach-O: the segments are cut at pages into pieces that stay and pieces
  without bytes in the file (`__RODATA_Z`, `__DATA_CONST_Z`, `__DATA_Z`). What
  stays is the code and its stubs, what dyld binds (`__got`),
  `__go_buildinfo` and `__go_fipsinfo`. The segment `__ZDATA` is added at the
  first page at or after `runtime.end`. dyld's tables and the numbers of
  symbols' sections are written anew, and the file is signed again.

What is added has a header, a table of chunks (of up to 4 MB, each compressed on
its own, or stored if that saves less than an eighth), the ranges to make
read-only, and the chunks.

A program that is not where it was linked to be has pointers in its data to
change. The loader cannot change those that are compressed. They are taken out of
`.reloc`, or of dyld's rebases, and each chunk has a list of its own, which
the thread that decompresses it applies.

The entry point is `_rt0_GOARCH_GOOS_zdata` rather than
`_rt0_GOARCH_GOOS` (so a program without `-zdata` has none of this), which
calls `zdataStart`, `zdataWork` and `zdataFinish` (`runtime/zdata_start.go`)
first. When they run there is no data with an initial value, no g, none of Go's
thread-local storage and no signal handler: they are nosplit, use no
table and no string, and have no write barriers. The memory they need
is in `.noptrbss`. They may be at any address: nothing may assume more
alignment of the program than the system's page. With more than 2 MB of data they make up to 7 threads
(clone, CreateThread, pthread_create), which share the chunks and end before the
program starts; if threads cannot be made there are fewer. Then read-only data is
made so (mprotect, VirtualProtect).

## The format

LZ77 and Huffman codes, described in `runtime/zdata.go`. What is
particular to data of programs: literals have a code for each position
modulo 4 where that is shorter, and the low 4 bits of an offset have a
code. The encoder (`cmd/link/internal/zdata`) has a binary-tree match finder
and a parse that is optimal by the statistics of the block; on Godot's
data it is within 3% of zstd -19. The decoder is in `runtime` and, for
the linker to check what it wrote, in `cmd/link/internal/zdata`; a test
keeps them the same.
