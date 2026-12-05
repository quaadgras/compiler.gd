# Goroutine sharing (gd fork)

Goal: no memory unsafety from a data race. In Go a race on a map, or on a
value of more than one word (an interface, a slice, a string), can break
memory safety: a table half grown, an interface's type with another
value's data. The operations that can go wrong take a lock, but only on
memory that more than one goroutine can reach, and the runtime knows which
that is.

> **Status:** in: the shared bit, its publication, the compiler's store
> barrier and the map lock (step 1); whole loads and stores of slices,
> strings and interfaces on every target but wasm (step 2); and what the
> compiler proves unshared from escape analysis, within a function (the
> first part of step 3). Not yet: the per-parameter "shares" bit in the
> callee masks, and local and shared objects in spans of their own (the
> end of this document).

## Turning it on: `GOEXPERIMENT=sharing`

All of this is an experiment, off by default since 2026-11-22:
`GOEXPERIMENT=sharing` turns it on (`internal/goexperiment.Sharing`, the
`goexperiment.sharing` build tag; the go command keys its cache by the
experiments, so the standard library is rebuilt for it). Off, none of it
runs, and it costs nothing:

- **The compiler** (`base.Invocation.Sharing`, from
  `buildcfg.Experiment.Sharing`): escape analysis builds the graph and
  walks it as stock escape analysis does (`walkAllEscape`), with
  escape-bits' candidates; the holes of the sharing analysis are the heap
  (`ownHeapHole`, `moveHole`, `checkHole`) or nothing (`shareHole`,
  `convShareHole`, `recvHeldHole`, `recvAnyHole`, `graph.go`); there are
  no tracked variables, dynamic roots, groups, typed roots, calls' bits,
  hand-overs, receivers' analysis or store sets, and no `ParamShares`,
  share records or masks (`ir.LocalSpans` is false). Ssagen has no tear
  guards, no publishing (`UseShareBarrier`) and no local objects; order
  makes no copies for the tear guards. The linker does not compute the
  share masks.
- **The runtime**: `sharingEnabled` and `localSpans` are false, and with
  them every path of `shared.go`: `isShared` and `publish` are inlined
  constants, `typedmemmove`, `typedslicecopy`, `growslice`, channels,
  `select` and `sync.Pool` neither publish nor lock, no span is local,
  `otherPages` has no size, `allocType` never finds a tag, and
  `GODEBUG=sharestats`/`sharesites` count nothing. `internal/runtime/maps`
  never asks whether a map is shared or local.

The escape decisions with it off are those of the walks without it: for
runtime, encoding/json, net/http and go/parser, `-m` says the same as the
compiler that ran the sharing walks and ignored them, and the code is the
same instruction for instruction. With it on, escape analysis is more
conservative in places (what is loaded from a map is reached from the
map; `test/escape_sharing.go`) and less in others (an argument stored
through another only).

`-d=noshare` is gone: the experiment is the one switch. The finer
`-d=nolocal...`, `-d=notear` and `-d=sharecheck` flags remain for
measurements and debugging within a sharing build.

## Shared objects

A heap object is *unshared* while only the goroutine that allocated it can
reach it, and *shared* from the moment a second one might. Sharing lasts
for the life of the object and goes to everything the object points to.
There is one bit per object, in a bitmap of its span that is allocated
when the span gets its first shared object (`runtime/shared.go`; the
pinner's bits are kept the same way). The sweeper carries the bits of the
objects that survive to the next cycle. Memory outside the heap is shared
unless it is a goroutine's stack: globals are.

The goroutine that hands an object over marks it, and all that is
reachable from it, *before* the pointer leaves its hands (`publish`).
That is what makes the bit usable without a lock:

- nothing else can reach an unshared graph, so it does not change under
  the walk;
- a goroutine that finds one of its own objects unshared knows that it
  still is, since only it could have shared it.

Marking is monotonic, so the walks cost at most one visit per object over
its life.

## Where pointers are handed over

- `go f(x)`: the closure (`newproc`).
- A send on a channel that is itself shared (`chansend`, `selectgo`). A
  channel only its goroutine reaches shares nothing; what it holds is
  shared with it when the channel is published. A receive from such a
  channel straight into shared memory goes by way of a temporary.

  **A send that hands over.** A pointer that the sender provably has no
  way left to is not shared by the send: its object goes to whoever
  receives it, who is then the only goroutine that reaches it, as the
  sender was (`runtime.chansendmove1`). What the object points to is
  shared as for any send (`publishContents`). The compiler shows it
  (`cmd/compile/internal/escape/move.go`) when:
  - the value sent is a variable that only ever holds allocations of the
    function (a tracked variable, below);
  - neither it nor a variable that may hold the same pointer, or one into
    the same object, is mentioned by a statement that may run after the
    send (up to a return; a loop's variables must be declared in its
    body; no `goto`, no deferred call that has it);
  - nothing else holds a pointer to the object: in the solved graph its
    address has flowed to those variables only. A callee has it for the
    call; what a callee keeps, returns or stores in another argument is
    another holder, as are an object, a slice, an interface or a closure
    that points to it.

  A send that is not shown to hand over shares, when it runs. A pointer
  received from a shared channel straight into shared memory is shared
  before it is stored (`chanrecv`). `go build -gcflags=-m` says which
  sends hand over; `-d=nomove` makes every send share.

  This is what makes handing work to another goroutine cost what doing
  it oneself costs: a message built and sent, and filled in by the
  goroutine that receives it, took 1.4 µs when the send shared it and
  takes 0.7 µs (0.3 µs with no sharing at all; the rest is the strings
  and slices the message points to, which are shared, and the tests of
  memory that is not). Not covered yet: a pointer that was itself
  received and is sent on, a value sent that is not a plain pointer, a
  send in a `select`, and the arguments of a `go` statement. (Receiving
  is not a source yet for a reason: a channel that only its goroutine
  has may hold a pointer that the goroutine still has elsewhere.)
- `sync.Pool.Put`: what a pool holds is shared, **unless the put hands
  it over**, by the same proof as a send: the variable put only ever
  holds allocations of the function or what `Get` returned
  (`p.Get().(*T)`), it is not mentioned again, and nothing else holds
  the object. Compiled code then calls `runtime.poolhandover` right
  before `Put`, which stores the object without sharing it and shares
  what it points to.

  The proof takes what `Get` returns for an object that nobody else
  has, or that is shared. That holds for what was put (handed over, or
  else shared by `Put`, also in a pool that only one goroutine has) and
  for what `New` returns if `New` does nothing but return an allocation
  (`return new(T)`, `return &T{...}`): the compiler marks such a
  function (`abi.FuncFlagFreshResult`) and `Get` looks the mark up.
  What any other `New` returns, `Get` shares: it could be kept
  elsewhere, in an object that is itself handed around.

  **Across calls.** Code that uses a pool has helpers: one returns
  what `Get` gave (`newPrinter`), one is given the object and puts it
  back (`func (p *pp) free()`), and that one is often deferred. So a
  function says two things of itself, which are exported with it:
  - `ir.Func.OwnedResult`: what it returns is always a variable as
    above (or it only returns an allocation), with nothing else holding
    the object. A call of it is then a source like `Get`.
  - `ir.Func.Consumes`: it hands a parameter over, to `Put` or to a
    function that does, and does nothing else that keeps the pointer
    (the same proof, for the parameter and the variables that only hold
    its pointer). A call of it is then a place that hands over, like
    `Put`: the caller, if the object is its own, calls `poolhandover`
    before the call, and the `Put` at the end finds the same pointer.
    A function that only consumes says nothing to the runtime itself.

  A deferred call that hands over (`defer p.free()`) runs when the
  function ends: nothing has to follow it, but no other deferred call
  may have the variable, the statement may not be in a loop, and the
  function may not return the object. The function that the compiler
  makes of the deferred call is recognised when it only makes that
  call with the function's variables, also when the call was inlined
  into it.

  A buffer taken from a pool, appended to 64 times and put back took
  1.0 µs and takes 0.45 µs (0.07 µs with no sharing at all). `gofmt` of
  `go`, `net` and `cmd/compile`, whose printer comes from a pool and
  took a lock for each of twelve million appends to its output, takes
  4.0 s of CPU where it took 5.5 (3.0 with no sharing at all).

  **A function that is only known when the program runs.** `fmt` passes
  its printer, as a `fmt.State`, to the `Format` method of an argument
  that has one, and that method may keep it: a holder, for the proof,
  in every `Printf` though few arguments have the method. But the
  function's escape mask says whether it keeps the argument
  ([escape-bits.md](escape-bits.md)), so the call asks. Where the
  argument is a pointer variable, and what is called and the other
  arguments are read with no call between, the mask is tested before
  the call and the object is shared if the function keeps it
  (`runtime.publishkept`); the call is then no holder. A function whose
  parameter is kept by such calls only says so
  (`ir.Func.KeptChecked`), for its callers' proofs. The test is made
  only for pointers to the types that the package hands over.

  An object that was shared this way is not handed over, and `Put`
  drops it if the pool's `New` only allocates: the pool would give it
  out again and again, to pay the locks of shared memory each time,
  where a new one is one allocation. (So is one that an unproven `Put`
  shared, when a proven one puts it next.)

  **A method of its own.** A buffer from a pool that is passed to
  `fmt.Fprintf` or `io.WriteString` is the receiver of a call of an
  interface's method there, which went to the heap: a holder. But all
  that such a call can do with the object is what a method of the
  object's own type does, and the caller knows the type where it
  converts the pointer to the interface type. So:

  - The receiver of a call of an interface's method flows to
    `recvHeldLoc`, besides the heap (`recvLoc`). A parameter that
    nothing keeps but that says so (`ir.Func.KeptByRecv`), and an
    argument of it flows to `recvHeldLoc` in the caller.
  - A conversion of a pointer to an interface type marks its edge if
    no method of the pointer's type that the interface type has keeps
    its receiver or returns it (`recvKeepsNothing`): the walk from
    `recvHeldLoc` does not follow that edge, so the object has no
    holder by it.
  - An interface that is asserted to have methods that its type does
    not have flows to `recvAnyLoc` (`ir.Func.KeptByAny`), which an edge
    is only cut from if no method at all of the type keeps its
    receiver. A pooled type has, as a rule, a method that puts it back
    in its pool, which is one that keeps it: so only the methods that
    can be called count, where that is known.
  - What a call of an interface's method returns may be its receiver;
    that edge (`edge.recvRes`) is not one that a holder is found along,
    since the receiver flows to `recvHeldLoc` anyway, and a method that
    returns its receiver is one that keeps it for `recvKeepsNothing`.

  With a pooled `bytes.Buffer`, `fmt.Fprintf(buf, "%d", x)` takes 148
  ns where it took 196 (77 with no sharing at all), and
  `io.WriteString` 50 where it took 76 (28).

  **What the mask says of how it keeps.** A function that is only
  known when the program runs answers by its mask, and the mask said
  "keeps" for one that calls a method of its parameter, as every real
  `Format` method does with its `fmt.State`: the printer was shared in
  each call of one, and dropped by the put. The mask now has a fourth
  bit for each argument (`ir.EscMaskHeld`, for 15 arguments where there
  were three bits for 21), which is clear if the function keeps the
  argument only by calls that check in turn, or by calling the methods
  that the parameter's interface type has (`KeptChecked` without
  `KeptByAny`; the note of the parameter says so, for every package
  that makes a mask of it). The test before the call takes that for
  "does not keep" if the pointer is passed as it is, or is converted to
  an interface type whose methods, as the pointer's type has them, keep
  nothing (`recvKeepsNothing`), which is what the caller knows and the
  function does not.

  A `Format` method that writes with `s.Write` takes 149 ns in
  `Sprintf("%v", x)` where it took 384 (67 with no sharing at all), one
  that calls `fmt.Fprintf(s, ...)` 293 where it took 392 (206).

  **A put that does not look.** A put that hands its object over asked
  whether the object was shared, which a call that found a keeper is
  all that makes it (or a pool that gives shared objects out: one whose
  `New` does not just allocate, or that had an object put that was not
  handed over). Until a call has found one (`runtime.keptSeen`), and in
  a pool that has no such objects (`sync.Pool.mixed`), it does not ask.
  To be wrong about it would keep a shared object in the pool, no more.

  Not covered: a function that asserts its parameter to have other
  methods (`io.WriteString(s, ...)` in a `Format` method: all methods
  of the printer's type would have to keep nothing, and those that are
  analysed with the call are not known then); one that passes its
  interface on to another function that is only known when the program
  runs (a `Format` method that calls another's: the test is only made
  for a pointer variable); a helper that was inlined, whose interface
  variable is a holder in the caller; and an object of which a callee
  converts the address of a field to an interface type (regexp's
  machine and its inputs).

  What an object that is handed over points to is shared by the put,
  but for a pointer into the object itself (the printer points to its
  own buffer field), which says nothing.

  **An object without pointers is not marked as shared**
  (`markShared`). Nothing in it is locked: what is stored whole is a
  string, a slice or an interface, which have pointers, and so do the
  maps and the atomic pointers that ask whether they are shared. It
  leads nowhere, and small ones share a block and would share its bit.
  So the buffers of bytes that a pooled object points to cost the walk
  at each put nothing, and leave their pages' bytes clear. A channel
  does ask whether it is shared, for what is sent on it: the header of
  one whose elements have pointers is allocated with pointers, also
  when it has no queue (`makechan`).

  `Sprintf("%d", x)` takes 93 ns where it took 107 (46 with no sharing
  at all), with a `String` method 353 where it took 428 (215), a struct
  1090 where it took 1340 (790). What is left is the walk of the
  object at each put, and the stores in it: the printer is in a page
  with shared objects, so each store of a slice or an interface calls
  the runtime to learn that the printer is not one.
- A store of a pointer in a global or in a shared object: the compiler's
  barrier, below.
- The runtime's own stores: `sync/atomic`'s pointer operations, the copies
  reflect and maps make (`reflect.typedmemmove`, `typedslicecopy`), a
  timer's function and argument, a finalizer's or a cleanup's object and
  function, and the object of a weak pointer (anyone who holds the weak
  pointer can make a strong one, and only the owner may publish).

## The store barrier

`cmd/compile/internal/ssa/writebarrier.go` already finds the stores of
pointers that are not stores in the stack. Before each one that may store
a heap pointer it calls `runtime.publishptr(dst, val)` (or
`publishmove(typ, dst, src)` for a copy), which publishes the value if
`dst` is shared. The call comes before the write barrier's test, which no
safe point may separate from the store, and each store gets its own
sequence: what a store publishes depends on the stores before it
(`x.f = y; global = x`).

No call is made for a store in an object that the function allocated and
has only initialized since (`isUnpublished`), which covers composite
literals. The runtime's packages are compiled without the barrier and
publish by hand. (A build without `GOEXPERIMENT=sharing` has no
barrier.)

## Maps

A map's header has a sequence lock, in every build (`doc/gd/maps.md`):
readers write nothing and check it, and a writer takes it with one
compare-and-swap and panics if it is held. Under this experiment a write
asks whether the map is shared (`internal/runtime/maps/shared.go`): what
it allocates for a shared map is shared from the start, and the writers
of a shared map wait for the lock instead of panicking, so "concurrent
map writes" is not reachable for a map goroutines share. The lock is held
for the operation only, so two goroutines that race on a map see a map;
they may still see an entry before its value is stored, or lose an
update.

## Values of more than one word

A slice, a string and an interface are several words. A goroutine that
loads one while another stores it can get the words of two values, and
then index past an array or call one type's method on another's value.
Loads and stores of such a value are made atomic with sequence locks
(`runtime/shared.go`, `cmd/compile/internal/ssagen/share.go`): one for
every 64 bytes, in a table of 16384 that an address indexes modulo its
megabyte, each with a cache line to itself so that goroutines that store
in neighbouring blocks do not write the same line; odd while a store
holds one.

- **A load** from memory that is not the stack reads the lock, loads the
  value, and reads the lock again, inline; if the lock moved or was held
  it calls the runtime, which does the same until it succeeds. It never
  asks whether the memory is shared: memory that is not has no other
  writer.
- **A store** there calls `runtime.sharestore`, which takes the locks of
  the pages it writes if the memory is shared (and only then), and
  `shareunlock` after. The goroutine is not preempted in between. A store
  of the length only (`s = s[:n]`, an append in place) is, in shared
  memory, still that if the length fits the capacity that is there now,
  and a store of the whole slice otherwise: another goroutine may have
  stored a shorter one since this one was loaded.
- **Before it calls** `sharestore`, compiled code loads one byte
  (`runtime.sharePages`, a byte for each 8 KiB page of memory, found from
  the address) that is zero unless something in a page like that one was
  ever shared; if it is zero there is no call. And if the runtime says
  the memory is not shared, the store that follows has no publishing
  calls either: there are two copies of the store.
- **A store of a whole string, slice or interface** has one copy: after
  the byte, compiled code calls `runtime.sharestorestring`,
  `sharestoreslice` or `sharestoreiface` with the value. If the memory is
  shared the runtime publishes what the value points to and stores it
  under the locks; if not it says so, and the function stores as it does
  in memory that is not shared. The shared store is in the runtime once,
  not in every function that has one.
- **The stores of one statement share their locks** where no
  synchronisation separates them: between two synchronisations no
  goroutine can tell stores made under one lock from stores made each
  under its own, and a program in which one could has no say in how they
  interleave (the Go memory model). An append in place to a slice of
  strings, slices or interfaces (`p.f = append(p.f, x)`) stores the
  slice and its new elements under one call of `runtime.sharestore2`,
  which takes the locks of both places in the order every goroutine
  takes locks in, and one of `shareunlock2`: one test and one copy of
  the stores where each had its own. Nothing between the two calls can
  fault, call or wait for another lock: the operands are evaluated
  before. An append that grew stores the pointer, the capacity and the
  length together: the length that is there may be another goroutine's,
  of a slice the new array is too short for. (`-d=nogroup` gives each
  store its locks back, for measurements.)
- **A function with its own exclusion** for what it loads and stores is
  marked `//go:notear` and has none of this (its pointer stores still
  publish): `sync.Pool`'s, where a P's private value is its own and the
  queues hand values over with atomics. Without it, and with the locks
  found from pages, every `sync.Pool` operation of every P took the same
  lock: 151 ns instead of 1.3; it is 1.9 now.
- **A copy** of a struct or array that holds such values is a load, a
  store, or (between two places that are not the stack) a call to
  `sharetypedmemmove`.
- `len` and `cap` of a slice in memory load one word and need no lock.
- The runtime's copies do the same: reflect's and maps' `typedmemmove`,
  `typedslicecopy`, `growslice`'s copy of the old array, a channel receive
  straight into shared memory.

Not guarded: memory the compiler knows no other goroutine can reach (an
object the function has just allocated, and what the next section finds);
a value an interface points to (never stored in); functions marked
`nosplit` or `norace` (syscall's, in the child of a fork). The equality
and hash functions the compiler writes load whole in every package, the
runtime's included, since all copies of one must be the same. `clear`
and the runtime's clears (`memclrHasPointers`, `typedmemclr`) take the
locks in shared memory. Where the runtime reads a value through its
address (boxing in an interface, a map key, a channel send), walk copies
the value to the stack first unless it is in a variable of the stack
(`order.go`'s `addrTemp`). On targets without an inline atomic load (386,
arm) the lock is read with a call. On arm64 a `DMB ISHLD` follows the
value's load, so that it is done before the lock is read again; the
runtime's own load has a barrier there too, and one after it takes a
lock, so that the lock is seen held before the stores are (without them
`TestSharedTear` failed one run in three on an Apple M-series machine,
and passes there now, as it always did on amd64).
`-gcflags=all=-d=notear` turns all this off, for measurements.

The loads are memory operations, so that the value's load stays between
them. That costs the optimizations that merge two loads of one field:
`for i := 0; i < len(p.b); i++ { p.b[i] }` checks its bounds again, where
`s := p.b` before the loop does not.

### By default: the interfaces, wherever they are

Without the sharing experiment (`GOEXPERIMENT=sharing`, off by default)
nothing is known to be shared or not, and the interfaces are guarded,
everywhere but in the stack: an interface is four words whose
payload is what its type word says (`fat-iface.md`), so a torn one is not
memory safe, and no instruction loads or stores 32 bytes atomically. A
racing program may load a stale interface, never one made of two. The
slices are not guarded, as in Go; the strings are, with 8-byte words
(next section). The guards are their own: on whether or not the experiment
is, `-gcflags=all=-d=notear` turns them off, for measurements.

- **A load** is the inline sequence check above, unchanged.
- **A store** of an interface takes the lock of the block where it
  starts, the one a load checks, inline (`ssagen`'s `shareStoreIface`):
  a plain load of the lock, a compare-and-swap from even to odd, the four
  words (with the write barrier), a store of the next even value (a plain
  `MOV` on amd64, `STLR` on arm64, which also has a `DMB ISHST` after
  the swap). If the swap fails, `runtime.ifacestore` waits for the lock.
  No `sharePages` byte, no `isShared`, no publishing. Other targets call
  `ifacestore` for every store.
- **Nothing may stop the goroutine while it holds a lock**: one that waits
  for it may be unable to let it run again (one P, or a stop of the world
  that waits for the waiter). The code from the swap to the release is
  marked unsafe for asynchronous preemption (`ShareLocked` and
  `ShareUnlocked`, which `liveness` reads); the pointer is checked for
  nil before, and the value is computed before. The swap itself is in it
  too: on amd64 its `SETEQ` comes after the lock is taken.
- **A struct or an array that holds interfaces** is stored as it is
  loaded: field by field, each interface whole under its own lock, when it
  is an SSA value; zeroed the same way; and copied or cleared by the
  runtime otherwise (`sharetypedmemmove`, `typedarrayclear`).
- **The runtime decides by type** (`tearKind`, `tearEnabled`): a value
  that holds an interface is copied whole wherever it is but in the
  goroutine's stack (`onCurStack`), shared or not: reflect's and maps'
  `typedmemmove`, `typedslicecopy` (`copy`, `reflect.Copy`), the old
  array in `growslice`, `makeslicecopy` and `growsliceBuf`, reflect's
  and maps' `typedmemclr`, `reflect.Value.Clear`, and `typedarrayclear`,
  which compiled code calls for `clear(s)` and the loops that do the same
  where it called `memclrHasPointers` (which has no type). Copies are
  made a few values at a time (at most 192 bytes) under the locks of both
  places, taken in the order of their indices, or as `shareRead` does if
  only the source is guarded; a larger value field by field.
  `reflect.ifaceE2I` stores whole too.
- **Where the runtime or reflect reads through an address** they copy
  whole first: a value sent by `reflect.Value.Send` or `reflect.Select`,
  a map key from reflect (`ifaceCopy`), the interface `reflect.Value.Elem`
  decomposes, the interface receiver or argument of `reflect.Value.Call`
  and of a method value (`ownReceiver`). `reflect.Value.SetZero` stores a
  nil interface whole. Compiled code passes temporaries of its stack:
  `addrTemp` copies a value that holds an interface unless it is in a
  variable of the stack, and so does the boxing in `convT`; a channel
  receive goes to a temporary.
- `sync.Pool`'s queues (`//go:notear`) and `atomic.Value` (its own
  sequence lock, over two `abi.EmptyInterface` slots, which hold no
  interface type) keep their protocols.

What made the first version of this hang (`log/slog`, `html/template`):
it took the locks of a store of a struct with `sharelock` and gave them
back with another call, `shareunlock`, both from the address. For an
address in the stack that the compiler did not know was one (a
variadic call's array, a closure's fields behind a nil check), the stack
could move in between (the second call grew it): the unlock then added
to another lock, which stayed odd forever, and the first stayed held.
Now the lock is found once and nothing between takes and gives it back
that can move the stack; and the nil checks are seen through.

Cost (amd64, 32 cores, default / `-d=notear`, best of 6, 2026-11-22):
encoding/json CodeEncoder 1.09, CodeDecoder 1.06; fmt with one CPU
SprintfString 1.15 (the printer's `arg` is stored in a pooled object: one
`LOCK CMPXCHG` a call), SprintfInt and FprintInt 1.03; net/http
HeaderWriteSubset and sort StableString1K no change (0.98 to 1.00; no
interface stores). fmt's parallel benchmarks at 8 CPUs are a few
nanoseconds and vary by 2x between runs either way. `cmd/gofmt` is 2.8%
larger (text 4.1%).

`TestIfaceTear` (`runtime/shared_test.go`) races stores of interfaces of
every representation (pointer, inline float64 and `[2]int64`, spread
string and slice) with loads, in a global, a field, an element
(with `clear`, `copy` and `append`), through a map, reflect, a channel,
and struct copies in registers and in memory; with `-d=notear` every
subtest fails. With `GOEXPERIMENT=sharing` the compiler is as in the
sections above; its runtime guards interfaces by type as well.

Not covered yet: a struct that holds an interface passed in registers
by `reflect.Value.Call` from a Value in memory (read word by word);
assembly that stores interfaces (none known in std).

### By default: the strings too, with one 16-byte access

A string is two words (`sso-string.md`): its address and its length, or
the bytes of a short one with a tag in the first word. A torn one (the
address of one and the length of another, or a tag and bytes with
another's address) is not memory safe, so without the experiment the
strings are guarded too, everywhere but in the stack, on the targets
with 8-byte words but wasm (`types.StringAligned16`, `runtime`'s
`stringsWhole`). A string is aligned to 16 there, so a string outside the
stack is one aligned 16-byte block, and:

- **Where an aligned 16-byte access is single-copy atomic** (amd64 with
  AVX, the Intel SDM and AMD's manual; arm64 with FEAT_LSE2, `LDP`/`STP`
  of X registers; `runtime.stringAtomic`, set by `cpuinit` from
  `internal/cpu`: `cpu.X86.HasAVX`, `cpu.ARM64.HasLSE2`, which Linux
  reports as `HWCAP_USCAT` and every Apple silicon has), a load is one
  16-byte load and a store one 16-byte store: `MOVUPS` through X14 with
  `MOVQ`/`PEXTRQ` or `MOVQ`/`PINSRQ` (`AMD64MOVOloadstr`,
  `AMD64MOVOstorestr`), `LDP`/`STP` on arm64. The SSA ops are
  `StringLoad16` and `StringStore16`; the write barrier pass gives the
  store the barrier of its first word (`StringStore16WB`). Compiled code
  tests `runtime.stringAtomic` first, but with GOAMD64=v3 or later. On
  amd64 below v3 the test is inside the operation (`MOVOloadstrchk`,
  `MOVOstorestrchk`), not a branch of the function: where the flag is
  false it calls `runtime.stringload16` or `runtime.stringstore16`
  (`asm_amd64.s`), stubs with conventions of their own (the address in
  X14 or R11, the value in X14) that keep every other register and
  load or store under the sequence lock, spinning without yielding. So
  the path that is hardly ever taken has no blocks, spills or memory
  state of its own, the barriers of consecutive stores are combined as
  with v3, and the operations use nothing later than SSE2. (The
  `net/http` server of 2026-12-05: 4.52 MB of text before, 4.24 after;
  4.08 with v3.)
- **A string or slice the function finds in the stack later** (the
  receiver of an inlined method that is `&local`: the builder sees a
  pointer, not the stack) is loaded and stored a word at a time by the
  rules of `generic.rules` for `StringLoad16` and `StringStore16` with
  `IsStackAddr`: `path.Clean`, whose `lazybuf` is a local, lost its 26
  guarded loads (`test/codegen/sharestack.go`). No
  lock, no sequence check: a stale string, never two. (The SDM's list of
  instructions whose aligned 16-byte accesses AVX makes atomic names the
  aligned forms, `MOVAPS`/`MOVDQA`; `MOVUPS` on an aligned address is the
  same access on every implementation, and does not fault on a string in
  a stack, which is aligned to 8 only.)
- **Otherwise** (no AVX or LSE2, `GODEBUG=cpu.avx=off` or `cpu.lse2=off`,
  and the other 64-bit targets) strings are guarded as interfaces are:
  a load checks the sequence lock of its block, inline (`shareLoad`), in
  `runtime.stringload` on arm64, or in the stub on amd64; a store takes
  the lock in `runtime.stringstore`, or in the stub on amd64. `CMPXCHG16B`, `LDXP`/`STXP` and `CASP` would
  fault on a string in read-only data, and the pool needs no new path.
- **The runtime decides by type** as for interfaces (`tearKind`'s
  `tearString`, `holdsIface`, `atomicOnly`): a value that holds strings
  but no interface is copied and cleared whole without locks, 16 bytes at
  a time (`memmove16`, `memclr16`: `MOVUPS` or `LDP`/`STP` loops, in the
  direction memmove copies), so each string, at an offset that is a
  multiple of 16, is read and written by one access; one that also holds
  interfaces is copied under the locks, 16 bytes at a time. Where the
  16-byte access is not atomic strings take the locks as interfaces do.
  That covers `typedmemmove` (reflect's, maps'), `typedslicecopy`
  (`copy`, `reflect.Copy`), `growslice`, `typedarrayclear` (`clear(s)`),
  `typedmemclr`, and the copies of a value the runtime reads through an
  address (`ifaceCopy`: map keys, channel sends). Compiled code loads a
  struct of strings field by field, each string whole, and stores it
  likewise; a larger one is copied by `sharetypedmemmove` (to a stack
  temporary it zeroes first, which is live across the call).
- reflect reads a spread string whole (`spreadWords`) where it made an
  interface of it word by word.
- `-gcflags=all=-d=notear` turns the string guards off with the others.
  Under `GOEXPERIMENT=sharing` strings are as the sections above say
  (sequence locks where shared), and the runtime's copies agree.

`TestStringTear` (`runtime/shared_test.go`) races stores of inline
strings of every length (0 to 15 bytes) and heap strings with loads that
check that the length and the bytes go together: a global, a field, an
element (`clear`, `copy` overlapping and not, `append`), an array copy, a
map's keys and values, reflect (`SetString`, `Set`, `String`,
`Interface`), a channel send and receive, struct copies in registers and
in memory, and a struct with an interface. It passes by default, with
`GODEBUG=cpu.avx=off`, on arm64 (qemu `-cpu max`, LSE2, and `-cpu
cortex-a57` or `cpu.lse2=off`, the locks), riscv64, ppc64le, s390x,
loong64 and mips64 (qemu, locks); with `-d=notear` it fails.

### By default: the slices too, with one 16-byte access

A slice is three words in stock Go; one torn between two stores (the
array of one and the capacity of another) indexes past an array. With
8-byte words but on wasm a slice is two words, 16 bytes, aligned to 16
(`slice16.md`): its pointer, and its length and capacity as uint32s; a
slice whose capacity does not fit is the address of an immutable header
in the heap and a marker. So the slices are guarded as the strings are,
everywhere but in the stack (`types.Has16`):

- A slice is packed before it is stored (the header of a huge one is
  made then, before any lock is taken) and unpacked after it is loaded.
- Where a 16-byte access is atomic (`runtime.stringAtomic`), a load is
  one 16-byte load and a store one 16-byte store, the ops of the strings
  (`StringLoad16`, `StringStore16` with the barrier of w0): no lock.
  Elsewhere a load checks the sequence lock of its block (or calls
  `runtime.shareloadslice`) and a store calls `runtime.slicestore` with
  the words; on amd64 both are the stubs of the strings.
- The runtime decides by type: a slice is `tearString` in `tearKind`, so
  a value that holds slices is copied and cleared 16 bytes at a time
  (`memmove16`, `memclr16`) or under the locks, as strings are.
- `s = s[:n]` and an append in place store the whole slice: its length
  is in a word with its capacity, which another goroutine's store may
  have changed (the stock length-only store would tear).
- `len` and `cap` of a slice in memory load its second word, whose
  length and capacity go together, and the whole slice if it is the
  marker of a huge one.

`TestSliceTear` (`runtime/slicetear_test.go`) races stores of slices of
distinct capacities, whose arrays hold a mark of their own, and of huge
ones, with loads that check the length, the capacity and the elements up
to the capacity: a global, a field, an element (`clear`, `copy`
overlapping both ways, `append`), an array copy, a map's values, reflect
(`Set`, `Interface`), a channel, struct copies in registers and in
memory, a struct with an interface and a string, and an interface. It
passes by default, with `GODEBUG=cpu.avx=off` (the locks), on arm64
(qemu `-cpu max`, LSE2; `cortex-a57`, the locks), riscv64, ppc64le,
ppc64, s390x, loong64 and mips64 (qemu, the locks); with `-d=notear` it
fails.

## What the compiler proves (`cmd/compile/internal/escape/shares.go`)

The solver has two more attributes. `attrShares`: the location's address
may flow to where another goroutine can reach it, which is the heap (a
global, memory stored in through an untracked pointer, a channel, a go
statement, a callee that keeps it) or a location that has the attribute.
`attrSharesValue`: the value held there may. A returned value flows to
neither: the caller is the same goroutine. An allocation without
`attrShares` is reached, while the function that made it runs, by that
function's goroutine only.

The code generator stores and loads through variables, so the facts it
needs are about variables (`ir.Name.Unshared`):

- `UnsharedStorage`: the variable's own memory is not shared (it matters
  for a variable moved to the heap);
- `UnsharedPointee`: every pointer the variable ever holds is to an
  unshared allocation of this function, or nil.

The graph knows where an address flows, but not all that a variable may
be assigned (a call's result, a load from the heap). So only *tracked*
variables can have `UnsharedPointee`: pointer and slice locals, not
address-taken, in no closure, whose every assignment, found in the
syntax, is from `new`, `&T{}`, `make`, a slice literal, `append` to, a
slice of, or the address of a part of what another tracked variable
points to, or another tracked variable.

A store through a pointer is, to stock escape analysis, a store in the
heap, which would make everything a function links together shared. For
tracked variables the graph has a location for what their allocations
hold, with `x = &contents`: a store through `x` flows there, a load
through `x` (or through a copy of `x`, tracked or not) flows from there,
and the contents are shared exactly when `x`'s value is. Variables that
may hold the same pointer have one contents location. For escaping, the
contents are the heap, as before: the escape tests' output is unchanged.

With the fact, `ssagen` generates plain loads and stores (`localExpr`),
and marks the pointer stores (`Store`'s auxint) so that the write barrier
pass adds no call to `publishptr`. Filling or appending to a local slice
of strings, and building a list or a tree of local nodes, cost what they
did.

**Checking it.** A wrong fact would be silent, so there is a mode that
checks them: with `-gcflags=all=-d=sharecheck`, every access that relies
on a fact first calls `runtime.sharecheck`, which throws if the memory is
shared (the runtime's bit is the witness). `go test -short
-gcflags=all=-d=sharecheck std` passes; it has found two things so far,
both in the runtime's bookkeeping and neither in the analysis (a store in
the runtime's own memory taken for a store in shared memory, which
published a pointer to a freed object). `TestSharedStatic` has the alias
cases that reasoning found: a store through one variable loaded through
another, an element's address, a slice of a slice, an append that moves,
a callee that publishes what its argument points to.
`-gcflags=all=-d=nolocal` turns the facts off.

Not proved: anything about a parameter, a result of a call that is not
inlined, or a pointer loaded from memory. That needs the fact to arrive
with the pointer: the next step.

## What it costs (amd64, 8 CPUs)

Everything on against everything off (`-d=noshare,checkptr=0`, the
switch then; `GOEXPERIMENT=sharing` now), the best of three runs,
2026-11-19, after the changes above:

| benchmark | off | on | |
|-----------|-----|----|-|
| `sync` Mutex, uncontended | 0.45 ns | 0.44 ns | 1.0 |
| `sort` 1000 ints | 8.1 µs | 8.2 µs | 1.0 |
| `strconv` Quote | 206 ns | 218 ns | 1.1 |
| `net/http` ReadRequest | 2.84 µs | 3.17 µs | 1.1 |
| `go/parser` Parse | 1.48 ms | 1.66 ms | 1.1 |
| `bufio` Writer flush | 9.1 ns | 11.2 ns | 1.2 |
| `fmt` Sprintf of a string | 9.7 ns | 13.5 ns | 1.4 |
| `regexp` one-pass | 249 ns | 349 ns | 1.4 |
| `sync` Pool | 1.2 ns | 1.9 ns | 1.5 |
| `sort` 1000 strings | 35 µs | 60 µs | 1.7 |
| `fmt` Sprintf of an int | 7.3 ns | 14.1 ns | 1.9 |
| `encoding/json` decoder | 2.25 ms | 4.70 ms | 2.1 |
| `sort` stable, 1000 strings | 80 µs | 169 µs | 2.1 |
| `fmt` Fprint of an int | 39 ns | 107 ns | 2.7 |
| `net/http` header write | 326 ns | 939 ns | 2.9 |
| `encoding/json` encoder | 0.64 ms | 1.88 ms | 2.9 |

The compiler, which is a Go program with a few pools and a lot of
slices, builds the standard library in 27.5 s with all of this in itself
and 23.3 s without: 18% more.

Before the lock table was by 64 bytes and `sync.Pool` had its pragma the
last ones were 6 to 35 times, and Pool itself 119.

What is left is of two kinds. Strings and slices sorted or copied in
place through a parameter, which the compiler knows nothing about: two
lock reads around each load, and a call for each store that the byte of
the page does not excuse. And objects that come from a `sync.Pool`, which
are shared for good once they have been in it: every store of a slice, a
string or an interface in one takes a lock (a buffer's `buf = append(buf,
...)`), and every pointer stored is looked up. Both want the next step.

Again on 2026-11-22, the same benchmarks and command: `net/http`
header write 2.82, `encoding/json` encoder 2.69, stable sort of
strings 2.24, `fmt` Fprint 2.09, decoder 1.90, sort of strings 1.65,
Sprintf of an int 1.64, `bufio` flush 1.57, Sprintf of a string 1.41,
`regexp` 1.36, `go/parser` 1.31, the rest about 1.1 or less (`sync.Pool`
1.09, down from 1.5). Then two changes to the stores of a whole
string, slice or interface in shared memory: the locks of the one or
two blocks of such a value are taken directly, and not through a
function for each; and a pointer that the memory holds already is not
published again (`b = append(b, x)` with room left). And a cache, per
P, of the last object that `isShared` found shared, good while the
sweep's generation is the same: a live object's shared bit is never
cleared, and one that a goroutine points to is not freed before the next
sweep. The encoder went to 2.15, the header write to 2.54, the decoder
to 1.81.

The encoder's state comes from a `sync.Pool` and is not handed over,
rightly: `MarshalEncode` passes it to the arshalers, which are only
known when the program runs, and a user's `MarshalToFunc` gets the
`*Encoder` and may keep it. What is left of its cost is the protocol of
a store in shared memory, half of it on one CPU (2.0 there). On eight
there is spinning on the locks of its own stores (its buffer, its
state machine's stacks), which a table four times as large did not
change: not two objects a megabyte apart, and not understood yet.

## Not covered

- Pointers stored by way of `unsafe` (as bytes, or through a `uintptr`).
- wasm: goroutines run one at a time there and are not preempted between
  instructions, so nothing is marked (`sharingEnabled`).
- User arenas are treated as shared and not walked.

## Local objects in spans of their own (step 3)

Decided with the user on 2026-11-19: whether an object is shared is
decided **when it is allocated**, by OR-ing every vector through which
its address, or anything reached from it, could get to another goroutine.
A vector that cannot be evaluated at the allocation counts as shared.
Nothing becomes shared later, so the page of a word says whether
another goroutine may read or write it. The user also wants the collector
to use it: when a goroutine exits or is collected, the local memory it
allocated is free.

Local memory was first a range of addresses of its own (64 GiB at the
first arena hint, with the stacks in its second half), so that the test
was one compare. The user dropped that on 2026-11-19: the decision is in
the bits that callers and callees pass, the address was only read for
what is stored through a pointer, and the range cost a second region in
the page allocator and rules for where the rest of the heap may be that
windows and macOS did not meet. Local objects are now in spans of their
own, anywhere in the heap.

### The invariant

A **local** object (and a stack) is reached only by the goroutine that
allocated it, and so is everything that is reached from it: nothing that a
local object leads to is ever shared, however deep. A shared object only
points to shared objects. A local object may point to shared ones.

It follows that code that only has a pointer `p` knows what to allocate
for a store through it: `p.f = new(T)` allocates as `p` is. Whoever shares
something loaded from `p`'s object makes `p`'s object shared, and that
is visible to whoever allocated it: in its own function, or through the
parameter tags (a callee that leaks what its parameter points to), or
because the callee is unknown.

### Done

- **Allocator** (`runtime`: `localSpans`, `spanClass.local`,
  `otherPages`). amd64 and arm64 on linux, darwin, freebsd, windows.
  Each size class has a second span class, for local objects, so a page
  of the heap has local objects or other ones, never both. A table
  (`otherPages`, 2^23 numbers, indexed by the page's address modulo its
  size) counts, for each place, the pages there that hold something else
  than local objects: the spans of the other classes, the stacks, the
  globals, and the first page (nil). A pointer whose page has zero points
  to a local object: one load in compiled code. Two pages 64 GiB apart
  have the same place, so in a heap that is spread wider some local
  objects are not known to be (and what is stored in them is then
  shared, which is safe). The table is 32 MB of zeroes that are only
  touched for the pages of the heap, four bytes for 8 KiB; it has no
  size where there are no spans of local objects (wasm). The limit
  would go with a bit per page in the arenas' own tables, at the price
  of two or three dependent loads for one. The size-specialized mallocs and the tiny
  allocator are for the other objects only for now.
- **Entry points**. A type descriptor passed to `newobject`, `mallocgc`,
  `makeslice*`, `growslice*` may be tagged (bit 0, `allocType`): the object
  is local. Untagged, as everything not compiled for it is (reflect,
  assembly, linkname), is shared.
- **Static decision** (`escape`: `attrSharesDeep`, `attrReturned`,
  `markLocal`). An allocation is local if it is in the heap and nothing
  reached from it flows, at any depth, to where another goroutine reaches
  or to a result (the caller is not known). What is loaded from the
  contents of a tracked variable's objects counts for those objects
  (`location.owners`). An address kept as an integer is shared
  (`shareLoc`). Not in the runtime's packages or reflect.
  `ir.miniExpr.LocalAlloc`, `ir.LocalObject` on a moved variable.
  `-d=nolocalalloc` turns it off, `-m=2` prints the decision and why not.
- **Oracle**. The store barrier, the publish walk and the per-object bit
  still run and still decide the guards. `GODEBUG=sharestats=1` counts the
  objects of each range and the local ones that were published all the
  same, each of which is a wrong decision; `=2` traces them, with where
  the object was allocated, `=3` throws.
  It also counts, of the objects that are not local, those without
  pointers (never marked) and those that were marked: the rest another
  goroutine never came to. `GODEBUG=sharesites=1` prints, at exit, the
  places that allocated the most of those (`shareSiteAlloc`): the first
  function on the stack that is not the runtime's or reflect's. On
  2026-11-21, 37 to 93% of the objects with pointers that were not local
  were never marked in the tests of `encoding/json`, `go/printer`,
  `go/types` and `net/http`; a program that only parses a file and reads
  the result has no local object at all, because `ast.Walk` passes every
  node to `Visitor.Visit`, a function that is not known where the node
  is allocated.

- **Dynamic roots** (`escape/shares.go`: `dynRootOf`, `localTag`). A
  store through a pure path from a local variable (`p.f = x`, `*p = x`,
  `p[i] = x`, the elements of `append(p.f, x)`) is a store in a container
  known at run time. An allocation that only flows to such containers
  gets a tag computed where it is allocated: 1 if all of them are local
  objects. Allowed containers: the one of the allocation's own
  statement (a plain assignment; without a call if the path loads), and a
  parameter that is never assigned. `ir.LocalTag` holds the expression
  (`(otherPages[uintptr(P)>>13 & (1<<23-1)] - 1) >> 63`, `escape`'s
  `localTest`), which the code generator
  adds to the type descriptor. `-d=nolocaldyn` turns it off. For Phase G
  these containers are the heap (`isDynRoot`).

- **Stacks are not local objects.** A container on a stack is not
  known to be local from where it is, since the function that has it may
  return or share what a callee stored in it: the pages of the stacks
  count in the table.
- **The bits of a call** (`runtime/shared.go`, `escape/callbits.go`,
  `ssagen`: `takeLocalBits`, `setLocalBits`). What the address cannot
  say, the caller says, in `g.localBits`, right before a direct call:
  - bit 0: nothing reached from the results of this call will be
    shared. The caller knows from a location that each result flows
    through. An allocation that the callee only returns has the bit as
    its tag.
  - bit k+1: nothing stored through argument k (the receiver first)
    will be shared: the argument is `&x`, or a tracked variable, whose
    allocations and contents nothing shared is reached from. In the
    callee, a store through a parameter that is never assigned is in a
    local container if the bit is set or if the parameter points to a
    local object.
  - A caller that returns the results, or passes on a parameter, says
    what it was told (`return f(x)`, `g(p)`).

  The word holds the bits in its 16 high bits and the address of the
  function they are for in the others. A function that uses them takes
  the word when it starts, leaves zero, and has the bits only if the
  address is its own (`ir.Func.LocalBitsVar`, a local variable). So a
  word that was not taken says nothing to another function, a function
  that is called indirectly or by code that knows nothing has zero, and
  the caller need not know whether the callee takes them
  (`TakesLocalBits`, exported, only saves the store). A panic clears the
  word before the deferred calls. `-d=nolocalbits` turns it off.
- **Where parameters go** (`ir.ParamShare`, exported with the function).
  The escape tag of a parameter says "the heap", which was "shared" for
  the caller: a method that stores in its receiver made the receiver's
  object shared. Each parameter now also says the least number of
  dereferences that give what another goroutine may reach, the
  parameters through which it is stored (`p.f = x` with `p` never
  assigned: for the caller, a store through its argument), and the
  results it reaches through an object in the heap. The caller's
  argument flows to a heap that nobody reaches by itself
  (`ownHeapLoc`), so that escaping is as before. The elements of an
  appended slice flow there too: the new array is where the result goes.
- **Escaping follows the same record.** `ParamShare.Heap` is the least
  number of dereferences that give what must be in the heap for another
  reason than a store through a parameter. A caller's argument that is
  only stored through another argument flows to what that argument
  points to, not to the heap: with `func set(t *T, p *int) { t.p = p }`,
  `set(&t, &y)` leaves `y` on the stack if `t` is, and moves it to the
  heap if `t` escapes ("y escapes if t does"). Only for `&x` of a
  variable: a tracked pointer's contents and the containers known at run
  time are the heap for escaping. What is stored deeper (`t.q[0] = p`),
  or in an object that the callee allocates, is in the heap as before.
- **Indirect calls.** A call of a closure or of an interface method
  stores the bits with the code pointer that it calls, so a function
  that is called that way has them too; a wrapper in between forwards
  bit 0 if it returns the results (it is compiled like any function),
  and otherwise the word matches no one. Arguments of a function that
  is not known still flow to the heap and are shared, so only bit 0 is
  ever set there: the escape masks would have to say, per argument,
  what `ParamShare` says.
- **Arguments of indirect calls** (`escape/callbits.go`: `callArgRoot`,
  `callArgTag`; `ir.EscMaskShared`). Dependencies between the arguments
  of a function that is only known at run time are for locality only:
  on the stack they cannot be honoured (a candidate may be moved to the
  heap by a later call, and an address does not say how long its
  variable lives). A local object does not move and may be stored in
  any local object, but it must be local from birth, so the rule is:
  **an object is local for an indirect callee only if the callee is
  known where the object is allocated; otherwise it is shared.**
  - The escape mask that closures and itabs carry has, after the 21
    bits "the function keeps argument k", 21 bits "what it keeps may be
    reached by another goroutine" and 21 bits "it is stored through the
    receiver". They come from the parameters' escape notes (a ninth
    byte, from `ParamShare`), so every carrier of a function's mask
    agrees. A function with nothing known says that all is shared.
  - An argument of an unknown callee flows to a dynamic root of its
    own. An object that is allocated in the arguments, in the call's
    statement, and flows nowhere else, has as its tag what the mask
    says: local if the callee does not keep the argument; or keeps it
    where no other goroutine reaches; or stores it through its receiver
    and the receiver points to a local object. What is called must be a
    local variable or a method of an interface that is one. A nil
    function reads a mask that says "shared" (the call panics after the
    arguments are evaluated, as before).
  - Not yet: a callee that is a parameter of the allocating function,
    for objects allocated before the call's statement;
    `r.list = append(r.list, p)` in the callee (deeper than the
    receiver: shared).
- **Interfaces** (`escape/recv.go`). The method that an interface call
  runs is only known when the program runs, but an interface value is
  made by a conversion, of a value whose type says what the methods are.
  The rule is on the conversion, once for all the calls there will be:
  - A value of type `T` converted to the interface type `I` is shared
    unless every method of `I`, as `T` has it, keeps its receiver to
    the goroutine: it does not let another goroutine reach it or what it
    leads to, nor store it through another parameter (`convOK`, from
    the methods' `ParamShare`; a method that is not analysed yet, or is
    not Go, fails). Functions are analysed methods first, so that a
    conversion finds its methods done unless one of them needs the
    function that converts.
  - A call `i.M()` then says nothing about which goroutines reach its
    receiver: whatever `i` holds answered for `M` where it was
    converted. The receiver is in the heap, as before, and what the
    call returns may be the receiver or what it leads to, as for a
    function that returns a field of its argument.
  - An interface asserted to hold a value of another interface type
    (`i.(J)`, a case of a type switch) may have methods called that its
    conversion did not answer for: unless `i`'s own type has all of
    `J`'s methods, what it holds is shared.
  - A value that is not a pointer is in a box that is only read: the
    box needs no place in this, and is not allocated with the local
    objects.

  The first version (2026-11-19, a few hours earlier) had the receiver
  of each call as a root and checked the conversions that reached it;
  it could not say anything of an interface loaded from a container,
  which is where `go/types` and `go/ast` keep theirs. `-d=nolocalrecv`
  turns the rule off.
- **What is only read is not shared** (the user, 2026-11-19; `edge.ro`,
  `escape`'s `readOnlyOn`). What a string points to is never written, so
  who reaches a string says nothing of who may write what it was loaded
  from: `ch <- obj.name` does not make `obj` shared. Every flow of a
  value of type string is a read-only edge, which counts for escaping
  and not for sharing: the solver keeps, for each walk, the least
  dereferences of the paths without such an edge, and the marks for
  sharing, the containers known at run time, the results and the
  parameters' `ParamShare` follow those paths only.
  - The bytes of a string are not allocated with the local objects
    (they would be reached by other goroutines, which is harmless for
    the locks and not for freeing a goroutine's memory when it exits).
  - A string made of memory that was not allocated for one
    (`unsafe.String`, a load through a pointer converted from another
    type) makes that memory shared from then on (`aliasHole`): a
    `strings.Builder`'s buffer, once `String` is called.
  - The address of a string variable is not a string.
  - `-d=nolocalro` turns it off. Only strings so far: an object that is
    never written after it is built would count as well, which needs
    to know that nothing writes it.
- **Maps** (`escape`'s `mapsOn`, `runtime.makemap`,
  `internal/runtime/maps`). A map is a container as an object is: what
  `m[k] = v` stores (the key too) is where the map is, the heap for
  escaping, and what `m[k]` or a range loads is reached from the map. So
  a map is a tracked variable or a container known at run time like a
  pointer, `make(map...)` and a map literal are allocations that can be
  local (the type passed to `makemap` is tagged; a small map that is
  local is made by `makemap`, not `makemap_small`, which has no type),
  and a value stored in a map that is a local object is local. The
  runtime allocates what a map needs as its header is: the directory,
  the tables, the groups and the keys and elements that are kept apart
  (`Map.local`, `table.local`). A clone is not local. A parameter that
  a map element is returned from leaks at one dereference now
  (`leaking param: m to result ~r0 level=1`): escaping is as before,
  since what a map holds is in the heap. `-d=nolocalmap` turns it off.
- Variables that are moved to the heap with the same tag are still
  allocated together.

What it finds, measured with `-m=2` and `GODEBUG=sharestats=1`
(2026-11-19):

- A program that builds trees through methods (`root := new(node)`,
  `root.add(...)` with `n.kids = append(n.kids, &node{})`): 88% of the
  objects local, none published.
- Allocation sites that can be local (statically or by a tag), before
  and after the bits: `encoding/json` 4 → 84 of 140, `strings` 72 of
  129, `regexp/syntax` 139 of 262, `go/parser` 52 of 598 (the rest are
  stored in interfaces or passed to unknown callees).
- No local object was published in the tests of `encoding/json`,
  `regexp`, `text/template`, `go/parser`, `strconv`, `net/http`,
  `go/types`. Few objects are local there (1% in `go/types` and
  `net/http`): tests are called through function values and hand their
  results to `reflect.DeepEqual` and `fmt`.

### What the linker knows of the functions that are only known when the program runs

Measured on 2026-11-21 (`GODEBUG=sharesites=1`): the objects that are
not local and that no other goroutine ever reaches are, first of all,
the ones that are passed to a function value or to a method of an
interface some time after they are allocated. Nobody knows there which
function that will be, so by the rule above they are shared from birth.

The linker knows all the functions that it may be. A **class** is the
methods with one name and signature, of all the types of the program, or
the function values with one signature. For each class that compiled
code asks about, the program has a word that is an escape mask: the
masks of all the functions of the class, ORed
(`cmd/compile/internal/ir/sharelink.go`,
`cmd/link/internal/ld/sharemask.go`).

- **Compiler.** The argument of such a call flows to a *link root*, a
  dynamic root whose tag is read from the class's word
  (`escape/callbits.go`: `linkRoot`, `linkTag`). The word can be read
  anywhere, so the object may have been allocated long before, and in
  another function: a parameter that flows to a link root says so
  (`ir.ParamShare.Links`, at most four), the caller's argument flows to
  a link root of its own, and the bits of a call are computed from the
  words where a result depends on them. The word of a call whose
  function is known in the statement that allocates is still read from
  the closure or the method table, which says more (what is stored
  through a receiver that is local).
- **Records.** Every function that may be called so has a record, a
  symbol that the program has if it has the function: a method by its
  code, a function with a name by its function value, a closure or a
  method value by its code; a method in assembly by its type, with a
  mask that says that it does anything. The record has the class, the
  mask and the links of the parameters. The mask is the one the linker
  starts from: a parameter that is only shared if a function that it is
  passed on to shares it is not shared there (`ir.EscNoteLinked`,
  `ir.EscMaskBaseOf`), where the masks that are read when the program
  runs say that it is.
- **Linker.** After the dead code is found, the records of what is left
  are read and the words computed until nothing changes: a function
  shares a parameter if a function of a class that it passes it on to
  does. So a method that calls a method of the same name on what it
  holds (a visitor that walks its children) shares nothing if none of
  them does. The records are then dropped.
- **Type parameters.** A call in a function with type parameters, of a
  function whose signature has one, reads no word. A function whose
  signature has one has a pattern for its class, which stands for every
  class that it matches: a closure of such a function is called as a
  function value of each of its instances.
- **What the linker cannot know.** The compiler writes the words with
  all bits set, and they stay so in a plugin, a shared library, or a
  program that can load one. If the program has `reflect.MakeFunc`, the
  words of the function values stay. Reflect also makes function values
  of methods (`Value.Method(i).Interface()`), so if the program has that
  (anything that prints with `fmt` does), the methods are counted with
  the function values of their signature. A function value made of
  memory by unsafe code, or defined in assembly without a Go declaration,
  is not known.
- **Receivers.** A class's word has no bit for the receiver, so the
  receivers of the methods with one name and signature are a class of
  their own (`ir.ShareKeyRecv`, key `R.`): its word has one argument,
  the receiver, and says whether a method of the class lets another
  goroutine reach its receiver or stores it through another parameter,
  which is what a conversion asks of a method (`convOK`). A value that
  is converted to an interface type, or asserted to be of one, where
  its methods are not all known to keep their receiver (a type with a
  shape, a method that is not analysed yet), flows to the link roots of
  the receivers of the interface's methods, at most four
  (`escape/recv.go`: `recvLinkHoles`), where it was shared.
- **A parameter that only has its own methods called.** A function says
  of a parameter that it keeps it only by calls that check
  (`ir.Func.KeptChecked`, for a hand-over), which is also so of one that
  it only calls methods of, and its callers' arguments then went to the
  heap of the calls that check, where the object is shared when the
  program runs if the function that is called keeps it: none could be a
  local object. A function now also says whether a call that checks is
  among them (`ir.Func.KeptCalls`), and without one the argument goes to
  the heap of the receivers, which no other goroutine reaches by itself.
- `-d=nolocallink` turns it off in the compiler. `-ldflags=-v` prints
  how many words and records a program has, `-v=2` each word.
  `-gcflags=-m=2` now also prints, for a value that is shared, where it
  flows to and how (`is shared by`).
- **Measured** (local objects in the tests: before, with the words of
  the arguments, and with those of the receivers): `encoding/json` 1519,
  2159, 2166; `go/types` 39645, 55895, 103230; `net/http` 39693, 42055,
  42573; `go/printer` 4841, 4889, 9807; no local object was published.
  That is still little: an object has other ways to be shared, and one
  is enough. The nodes that `go/parser` makes are still shared, because
  `ast.Walk` passes the node to `fmt.Sprintf` in a branch that panics,
  and what `fmt` prints is shared (the printer keeps it while it
  prints, and calls its methods).

### What a function does with its arguments' structures (design, 2026-11-21)

Decided with the user on 2026-11-21, to get past stores that go deeper
than a parameter (`ident.Obj.Decl = decl`): "Functions can include a
short function that uses the facts passed in about their arguments to
return/record relationships structurally", as bits (nothing is recorded
when the program runs; every answer is derived where an object is
allocated), with one fact for each pointer argument: *every object that
is reached from it is local*.

The short function of a function is, so far, data that the compiler and
the linker evaluate, since a function of a few bits is a table: what
`ir.ParamShare` says of each parameter (`Share`, `Via`, `Links`, and now
`Deep`), with the bits of the call as its input. It becomes code only if
a fact has to be computed from what the program holds when it runs.

**The fact that a caller passes.** Bit k+1 of a call's bits said that
nothing that is stored *through argument k* is shared. For a parameter
whose bit the function reads for a deeper store (`ir.Func.DeepBits`) it
says more: every object reached from argument k is local, so that a
pointer may be stored in any of them. A caller that cannot say so
passes 0.

**In the function that is called.**
- A variable is *derived* from parameters if all that it is ever
  assigned is a path from a parameter that is never assigned, or from
  another derived variable (`p.f`, `*p`, `p[i]`, the value of a range
  over one, the variable of a type switch on one): what it points to is
  reached from those parameters' arguments.
- A store through a path that starts at a derived variable, or through
  a path deeper than a parameter itself, is a store in an object that
  is reached from those parameters. Its dynamic root has their mask
  (`dynRoot.deep`).
- A parameter that flows to such a root is stored in what those
  parameters reach: `ParamShare.Deep` has their bits (it was `Share`).
- An object that the function allocates and that flows to such a root
  is local if the root's container is (the page of the pointer, where
  that can be read in the statement, as before), or else if the bits of
  those parameters are set.

**In the caller, for a direct call.** For each argument j that some
parameter is stored in the structure of, or whose bit the function reads
so:
- if the argument is a parameter of the caller, or derived from some,
  the caller's own parameter is stored in what those reach (a root with
  no path and their mask), and the bit that it passes is its own bits
  of those, which it then reads so too;
- otherwise the argument has a *group*: a location that the argument
  flows to, so that a walk from it finds everything that the argument
  reaches (as the walks that find what an object leads to do). The
  argument i that is stored in it flows to the group (it is one of what
  the argument reaches from then on) and to the group's *condition*, a
  dynamic root whose tag is the bit that the caller passes for j: all
  that the group reaches is local. The walk from the condition reaches
  everything that argument i reaches, so each of those objects is local
  only if the condition holds.

**The condition of a group** is known when the graph is solved: of
every location that the walk from the group finds,
- an allocation of the function: it must not be shared for good, and
  the dynamic roots that it flows to are conditions of the group (the
  group's own condition is not one); if it is returned, the function's
  own bit 0 is;
- a parameter of the function, never assigned: its own bit, read as
  above;
- the result of a call: the function called must return only objects
  that are local exactly when it is told that its results stay local
  (`ir.Func.ResultExact`), and where the result goes is a condition as
  for an allocation;
- a variable that something is loaded through and that is not tracked,
  or the *unknown source*: not known, the condition is false. The
  unknown source is a location that every pointer which the graph did
  not follow flows from: a load of a global, the result of a call that
  is not recorded, a receive.
A dynamic root that cannot be read at the call (the page of a pointer
in another statement) makes it false.

**Through a call of a function that is only known when the program
runs** (not started): the class's word has the relations of its
arguments too (argument i is stored in what argument j, or the
receiver, reaches), and such a call passes its bits, in `g.localBits`
with the address of the function that is called, so that the function
allocates as its caller says.

Built in this order: the function's side and `ParamShare.Deep`, with a
caller that takes `Deep` for shared; then groups for direct calls; then
the words and the bits of dynamic calls. `-d=nolocaldeep` turns it off.

**Done**: the function's side (`escape/deep.go`: `deriveFromParams`,
`dynRoot.deep`, `ParamShare.Deep`), and a caller that passes on its own
parameters (`deepRoot`). In `go/parser` 417 variables are derived from
parameters, and `(*resolver).declare` says that `decl` and `data` are
stored in what `idents` reaches.

**Done too** (`escape/groups.go`): the groups of the arguments of
direct calls and their conditions, the bit that a caller passes for a
parameter whose bit the function reads so (`ir.Func.DeepBits`), what a
function may store in a parameter's structure that its caller does not
know (`ir.Func.DirtyInto`), whether its results are exactly as local as
it is told (`ir.Func.ResultExact`), and the unknown source. A store
through a path from a variable of the function that is not a parameter
nor derived from some (`root.kids = append(root.kids, leaf())`) has the
group of that variable, where it had a root of its statement that the
result of a call could not read. A structure that takes such stores is
local as a whole or not at all. A program that builds a tree with one
function, has another store in each node a pointer to an object that
points back, and reads it, had no local object and has all 15000;
`TestSharedDeep` in `runtime`.

As built, with what differs from the notes below:
- Every membership root has the locations of its own function only, and
  its walk stops at another function's. The first version had a pair of
  roots for each store, and then one root for each function whose walk
  went on into the functions of its batch: in a large batch every
  location was in thousands of roots, and `go/types` took 48 seconds to
  compile. What comes from another function of the batch is then the
  result of a recorded call, which answers for it by `ResultExact`
  (computed for the batch until nothing changes, from all true), or an
  argument; anything else makes the root one that does not know all
  (`dynRoot.crossed`).
- A function has four roots for its stores through variables that are
  not tracked (the variables and what is stored, for those that are
  parameters or derived from them, and for the others), for
  `DirtyInto`. What a group of the function gains by such a store is
  found when its condition is asked for, by walking back from the
  variable and from what is stored (`membersOf`, `reachTo`).
- An argument of a call of a function of the same batch, or of one that
  is only known when the program runs, flows to the dirt of the
  function: nobody knows what is stored in it.
- A marker (`location.marker`) holds nothing: the proofs of a hand-over,
  the candidates for a caller's buffer and what outlives a loop do not
  count it.
- A variable that holds the result of a function which returns an
  object that is its caller's alone had contents that were shared from
  the start, since the object may be a pool's (two days before). That
  made the result of every constructor shared. It is so now only if the
  function may return a pool's object (`ir.Func.PoolResult`).

**Functions that nobody knows at the call, first half** (done): what
an argument reaches was the dirt of the function where it was passed to
a function that is only known when the program runs, or to one of the
function's own batch. Now:
- A function says in which parameters' structures it stores anything at
  all (`ir.Func.StoresInto`): a parameter that flows to a variable which
  it stores through, or that it passes to a function that does. For the
  functions of a batch that is computed when the graph is solved, until
  nothing changes, and an argument of a call of one of them is dirt only
  if that function stores in what the parameter reaches
  (`pendingDirt`), or passes it on to a function that nobody knows.
- A function's record for the linker has the same, with the classes
  that it passes each parameter on to, and the linker computes for each
  class the arguments in whose structures a function of the class may
  store: bits `ir.ShareWordStores`+k of the class's word.
- A group's condition has, for each class that a member is passed to,
  that no function of the class shares the member, and that none stores
  in what it reaches (`groupCond.links`); for the classes that a member
  is the receiver of, only the second (`groupCond.stores`, from a
  membership root with the class's key, `classMarker`: a link root
  there made every receiver depend on whether a method of that name
  shares its receiver, which the conversion had answered better, and
  was a holder for the hand-over proofs). A parameter that is passed on
  as a receiver says so (`ir.ParamShare.StoreLinks`).
- The conditions of the groups are computed together, in the order of
  the locations, each from what the others are so far, until nothing
  changes (`solveConds`), with what a group's members say by themselves
  computed once (`groupInfoOf`): asked for one by one, the result
  depended on which was asked first, and computed all anew each time,
  the compiler took nine minutes to build.

A structure that is also passed to a method of an interface which only
reads it, whichever method that is, is local as a whole (`TestSharedDeep`);
one that is passed to an interface of which some method stores in it is
not, since that method allocates what it stores with no bits of a call.
That is the second half: the relations of a class's arguments in its
word, and the bits of a call of a function that is only known when the
program runs.

**Functions that nobody knows at the call, second half** (done): a call
of a function that is only known when the program runs passes bits, and
the class's word says what its functions do with their arguments'
structures.
- The first half had a hole: a function that is only known when the
  program runs may store one argument in what another reaches (a
  visitor that keeps the node, or a node that is given the visitor), and
  nothing said so. The stored argument then stayed local in a structure
  that another goroutine reaches.
- A function's record says, for each parameter, whether it is stored in
  what another parameter reaches, and whether something is stored in
  what it reaches (`ir.ShareMix`, from `ParamShare.Deep`, `Via`,
  `MixLinks` and `MixGroups`), with the classes that it passes the
  parameters on to together. The linker computes them for the class:
  bit `ShareWordMixRecv` (the receiver is stored in another's),
  `ShareWordMixArg`+k (argument k is), `ShareWordMixDstRecv` and
  `ShareWordMixDst`+k (something is stored in the receiver's, in
  argument k's), and `ShareWordMix` where nobody knows. The two
  directions are apart because one bit for both made every structure
  that is only read depend on what the others do.
- At the call each argument flows to a mix root of its class and place
  (`mixRoot`): it is where all the arguments of the call are (their
  group, `dynG`) if the word says that it is stored in another's. Once
  for the argument itself, and once for what it reaches, which is stored
  with it if the function stores anything there. A function with such a
  call says of its parameters which class decides (`ParamShare.MixLinks`
  for the object, `MixGroups` for its structure).
- The bits of the call: bit k+1 is set if what argument k reaches is
  all local, which is its group's tag, or the caller's own bit if the
  argument is derived from a parameter. So a method that is called
  through an interface and stores in the tree that it is given allocates
  what it stores as its caller says (`TestSharedDeep`, the writers); if
  another method of that name plants something that its caller does not
  know (`deepPlants`), the class's word says so and the structure is not
  local.
- Whether a function may store what nobody knows in an argument's
  structure is asked of the class (`classMarker`, bits
  `ShareWordStores`+k, from `ir.Func.DirtyInto`), and no longer assumed
  of every call without a body.

What this costs: closures that are passed to `ast.Inspect` had captured
variables that were local, and are not now (`go/printer`'s tests: 5263
local objects, 9807 before). `Inspect` calls `Visitor.Visit`, and of
the five methods of that name `(*go/parser.resolver).Visit` says that it
may store its receiver in what the node reaches. It does not: it is in
one batch with the functions that walk for it, and a function of the
same batch has no facts when its caller's graph is built. That is next.

Looked at closer (the same night), that method does store what its
receiver reaches in the nodes: the objects of the resolver's scopes go
in the identifiers. So the class's answer is right, and the closures
that `Inspect` is given are local only where the tree that they walk
is: the parser's tree has to be local as a whole first. What stands in
the way there, as `-m=4` now says for each function (`stores what its
caller does not know`, `is dirt`, `the results of ... are not exact`,
`a pointer from where the graph does not follow`):

- **A function that returns what it has stored in what a parameter
  reaches** (done): `(*parser).consumeCommentGroup` appends the group
  to the parser's list and returns it. The object is local only if the
  caller says so both of the results and of the parameter's structure,
  so its results were not exact and it stored what its caller did not
  know. Now `ir.Func.ResultDeep` has the parameters in whose structures
  the results are stored, a caller's result flows to what the argument
  reaches (the deep root of the caller's own parameters, or the
  argument's group and its condition; where nobody knows all that the
  argument reaches, nothing: the call says so with the argument's bit
  and the callee's tag makes the object shared), and such an object,
  or the result of a function whose results are exact, is one that the
  caller knows (`knownStored`). Only bits that come from stores count:
  a function that returns its parameter, or what it has stored through
  the parameter itself, is as before (`groupCond.from`): `append`-like
  functions were shared for a while otherwise. For a callee of the same
  batch the caller's graph has no such flow, and its results are not
  taken as exact (`condOnce`). `TestSharedDeep`, the last two cases.
- Open: the closure that `(*parser).init` gives the scanner (stored
  through `&p.scanner`, a path from a parameter, and shared);
  `(*parser).error` (`p.file.Position(pos)`: a result that is a struct
  with a string, which no call site records); statement roots (`stored
  where only its statement can tell`) in most of the functions that
  build nodes; the results of functions of the same batch, which the
  recursive part of the parser is.

Open: the object file of a package (not what it exports) differs by one
relocation in about one build in five when other packages are compiled
at the same time; seen on `go/token` on 2026-11-21, not traced.

**How the groups were to be built** (the notes of 2026-11-21, before):
- A walk does not go past a location that escapes unless the root has
  something to tell it (`wantsDyn`). So a group is a dynamic root: every
  location that the argument reaches then has the group among its roots,
  which is how its members are found when the graph is solved. That
  membership is recorded apart from `location.dyn` (which has a limit,
  over which a location is shared and forgets its roots), and what
  counts `dyn` to tell whether a location stays local (`stays`,
  `staysPointee`, the bits of a call's results) must not count it.
- The condition is a second root, which only the argument that is
  stored flows to: a member that is not stored anywhere by the call
  keeps its own tag.
- A store through a variable that is not tracked (`q.f = y`, with `q`
  the result of a call) goes to a root of its statement or to the heap,
  and `y` is then reached from what `q` points to without the graph
  saying so. For the groups to find it, such a store also has an edge
  from `y` to `q` that only the walks for sharing follow (`edge.share`):
  `y` is where `q` is.
- The result of a call that is recorded has a location of its own
  already (`callSite.res`); it needs the function called (for
  `ResultExact`).
- A function of the same batch has no facts yet when its caller's graph
  is built: its parameters' bits are 0 unless the caller passes on its
  own.

### A step back: field classes (2026-11-22, a design that is not built)

All of the above proves, for an object that is stored in what a
parameter reaches, that everything which the argument reaches is local.
That is more than is needed, and false of ordinary structures, in which
local objects point to shared ones: the one thing that must hold is
that no shared object points to a local one. The user's idea: a local
object may keep references to shared memory if the fields that do are
known.

The design under consideration keeps the decision at the allocation (an
object that becomes shared later would make an arena that is freed when
the goroutine exits much harder: its objects would have to be traced
and handed over one by one), and asks only whether each container that
the pointer is stored in is local: by a test of the container's address
where it exists before the allocation, by the bit of the call's results
where it is allocated later, and otherwise by the class of the fields
on the path to it. Each field that holds a pointer has one class for
the whole program, from all the stores in it: *holder* (in a local
object it holds only local pointers or nil), or *mixed*. A container
that is reached from a local root through holder fields is local.

A census of the stores says how many fields could be holders
(`-gcflags=all=-d=fieldcensus=1`, `escape/census.go`, summed by
`doc/gd/tools/fieldcensus.py`). It looks at each function once, without
order in time. Over the standard library, the compiler and the go
command together, as if one program: 6792 fields, elements and maps
with 112817 stores in containers that are not certainly shared.

| what demotes a field | holder fields | stores in them |
|---|---|---|
| a shared or unknown value | 92% | 52% |
| and a parameter | 63% | 21% |
| and the result of a call | 42% | 12% |

Of `go/ast`'s 126 fields 116 are holders in the first row and 90 in the
second. `Ident.Obj` is not, as expected (the parser's `unresolved`
is a package's variable), and `[]*ast.Ident` is not because `go/doc`
stores one of its own variables in such a slice, which takes
`[]ast.Expr` with it: the elements of a slice type are one field for
all the program, which is coarse, and a real program links less. The
fields that most often get a shared value are maps of tables, `error`
fields and `time.Time.loc`.

So the question is the 1842 fields in which a parameter is stored: each
is an obligation on the callers (the argument is local exactly when the
container is).

Followed further the same day, the census says no to classes that are
decided for the whole program without the call:

- Parameters and results followed through their callers (`-arg`,
  `-ret`, `-def`, `-esc` lines), for `cmd/gofmt` alone as one program:
  123 of `go/ast`'s 126 fields have no shared value reach them
  (`Ident.Obj` and two that hold errors and writers do).
- But a class must also be kept: what is stored in a field that is not
  a holder, or in a container that may be shared, has to be allocated
  shared, and then the fields that hold *that* are not holders either.
  With this rule and two classes, 33 of the 126 are left; the elements
  of `[]interface{}` are one field for all the program and take
  everything that is ever printed with them.
- Two classes are not enough anyway: a local container that holds
  shared values at times (the arguments of a `fmt` call) needs a third,
  *mixed*: anything, as long as nothing that is loaded from it is
  stored in what may be shared. With three classes, the origin of each
  store's container, and allocations as nodes of their own (what
  `fieldcensus.py` computes now): of `go/ast`'s fields in gofmt 8 are
  holders, 19 mixed and 99 shared, and 214 of the 487 allocations in
  `go/parser` may be local. Over everything, half of the allocations.

The census is crude (no order in time, the elements of a slice type as
one field, methods by name), and a finer one would do better. But the
way it fails is not crudeness: one decision per field or per parameter
for the whole program means that a helper which everything passes
through (`fmt.Errorf`, an `append` in a loop) joins all its callers,
and one of them that shares makes the others share. What the present
design has, and this would give up, is that a call says what holds *at
that call*, with bits that are computed when the program runs. That
has to stay. What should change is what the bits claim: not that
everything which an argument reaches is local, but that the containers
which are stored in are.

**Narrowing, first step** (done): a value that cannot lead to memory
which holds pointers (a string, a slice of bytes, a struct of those:
`leadsToPointers`) points to nothing that a pointer can be stored in.
Where it comes from says nothing of a structure that has it, so it is
no unknown member of a group (`unknownOf`, `location.leadsNowhere`),
and a function that stores one in what its parameter reaches stores
nothing that its caller does not know (`knownStored`). A variable of
such a type is still an object that holds a pointer. `(*parser).error`
and the resolver's `sprintf` are clean by this; 84 of the parser's
functions still store what their callers do not know, of 100.

**Stores through a variable that a closure captures** (done): such a
store was taken to share what is stored, since whether a location is
reassigned forgets what was before the capture. A variable that is
never assigned after it is declared, in its function or a closure
(`ir.ReassignOracle`), and whose address is not taken, is the same
pointer wherever it is read (`neverAssigned`). `(*parser).init` gives
the scanner a closure that has the parser, and stores through the
parser: it no longer stores what its caller does not know (83 of the
parser's functions do).

**Sharing by the type of what is shared** (`escape/typed.go`; off with
`-d=nolocaltyped=1`): `token.(*File).position` shares the file, which has
a mutex, so the scanner's methods say that what the scanner holds is
shared (`ParamShare.Share` = 2), by depth only, and the caller took
everything that is stored in the scanner as shared. The fact now says
*what* is shared, which is the user's idea of marking the fields that
are shared and treating the object as local otherwise.

- A value that a function shares of its argument flows to a share root
  of the parameter's type (`shareHoleOf`), walked like `shareLoc`. The
  walk goes by the types of the locations that it reaches with nothing
  dereferenced (`typedAt`): what may be the shared pointer, or a struct
  that holds it, is shared for that type (`location.shareOnly`), and
  the walk from it goes by the type in turn; a pointer to a larger
  object that the shared one may be a part of widens the type; an
  object whose address is the shared value, an interface, an
  `unsafe.Pointer`, and what is behind them are shared whatever their
  types; what can only lead to such a value "leads to what is shared"
  and no more; what cannot is not walked through.
- The first version was not sound: with it `net/http`'s tests had 107
  local objects that a shared one pointed to. `http.NewRequest` stores
  the body in the request that it returns, the graph has that as a flow
  from the body to the result without a dereference (it does not see
  the object), and the walk took such a flow to be of the same value,
  so that the body, of another type, stayed local in a request that
  was shared later. Now a flow that stands for what a function did
  with an argument is *loose* (`hole.loose`, `edge.loose`: to a call's
  results, and to what another argument points to), and what comes
  over one is shared with all that is behind it. A function says where
  that is not needed: it stores the parameter's own value as a field
  or an element of the object that the other parameter points to
  (`ParamShare.ViaDirect`), which the walk from the place of the store
  finds (the parameter comes to it by itself, through variables that
  only pass a value on).
- A function says of a parameter that it shares itself that a caller
  can go by its type, and of one that is shared one dereference down
  which field of the parameter's struct the shared value is in
  (`ParamShare.ShareTyped`, `ShareField`: the export data's function
  extension cannot name a type), if all the fields that could hold it
  have one type. Not a function that makes pointers of
  `unsafe.Pointer`, or calls one that does and shares by it
  (`ir.Func.ShareOpaque`).
- An allocation that is shared only for a type and not by its address
  may be local itself (`markLocal`).
- A variable that a closure captures and nothing assigns is as any
  other in the tags of what is stored through it, and where a function
  says what it stores through its parameters (`capturedAssigned`): the
  closure that `(*parser).init` gives the scanner is local if the
  parser is.

Checks: `TestSharedTyped`; the tests of the standard library run with
`GODEBUG=sharestats=3`, which stops at the first local object that a
shared one points to (the tests that compare what a child process
prints fail by the statistics alone); the toolchain building itself
and everything else under the same.

**The functions that call each other** (2026-11-22; the parser's
recursive part is one batch):

- *What a caller does with a result.* A function of the batch returns
  a node and its caller, of the same batch, stores it: the walk from
  the caller's store came through the function's result to its
  allocation, which then had the caller's place among its own, a place
  that it cannot tell of. 175 allocations in `go/parser` were "not
  local, stored where it cannot tell": every node of an expression or a
  statement. But the call says where its results go, with the bit of
  its results, and what is returned goes by that bit. So a walk that
  comes to a location through a result of its function, from a call of
  it, and by no other way (`hole.retFlow`, `hole.argFlow`,
  `location.viaF`), leaves no place there (`ownResult` in `walkOne`),
  and says nothing of the function's parameters by it. 13 are left, and
  436 allocations of `parser.go` have a tag (276 before). It is right
  for a function that calls itself too, where the caller's place was
  taken for the function's own and read in the wrong call
  (`-d=nolocalret=1` for the old way).
- *What is stored that the caller does not know.* A caller of the
  batch only knew whether the function that it calls stores anything
  at all in what a parameter reaches, and `p.next()` does. Where the
  argument is the caller's own parameter (or a copy of it: the
  receiver of a method that is inlined, `batch.copyOf`), the call
  passes the caller's bit on, what the function allocates and stores
  is as local as the caller's caller says, and what matters is whether
  the function stores what its caller does not know (`dynRoot.pendOwn`,
  `dirtOrStored`). That is solved for the batch together with whether
  results are as local as they are told, from nothing stored and all
  exact, until nothing changes (`solveGroups`), and the classes that
  such a function asks of its parameter the caller says of its own.
- The result of a function of the batch whose results are exact is
  something that the caller knows, as of any other (`knownStored`).

**Method values** (done): `f = p.parseImportSpec` sent what the
method's results may be loaded from to the heap where the value was
made, since nobody knows who calls it, and what the method says it
stores through its receiver went to the heap too, since there were no
arguments of a call to say whose. That was everything the parser holds,
untyped: in 77 of the parser's functions. Now the receiver is the
method's first argument when its facts are applied where the value is
made (the others go to the heap as before), the results go to the heap
that shares nothing, and a call through a function value has a loose
flow, dereferenced once, from the value to its results: who reaches a
result reaches what the value holds (`-d=nolocalmethval=1` for the old
way). And `-m=4` names the temporaries on an explained path, where they
were made.

A structure that holds the shared `*token.File` is not local as a
whole, which a function that only stores in other parts of it does not
need; but an experiment that ignored such members altogether changed
nothing in the parser, so that is not what binds there.

**What a function returns, and from where** (2026-11-22, later):

- *A bug in the first version of the walk state of results*: two ways
  to one location that disagreed on the function put the location back
  in the queue with its count of dereferences set to the way's, which
  may be more than the least: a walk could then say that a location is
  reached with more dereferences than it is, which errs on the side
  that is not safe for escaping. It was in 121b3e0858, which was never
  pushed, and is fixed: a location is queued again without its count.
- *A depth instead of a function* (`viaFrame`): the walk keeps how many
  calls it came into through their results and has not left through
  their arguments, and from which functions at the level of its root it
  went down the first; nothing below that level takes the place of a
  store (it is the call's to say), and a way out of a function through
  an argument at the first level, to a function that the walk did not
  come down from, is no way that a run of the program takes
  (`location.nodyn`). Two ways to a location merge to the lesser depth
  and both functions, so that the state does not collapse as a stack of
  calls did (tried: 262 tags in `parser.go`, against 442 now).
- *Conditions of results* (`ir.Func.ResultLinks`, `ResultStores`): a
  result that is converted to an interface type, or passed to a function
  only known when the program runs, is local only if what the linker
  says of those classes holds; the caller asks the same of what it has
  of the result, instead of the function being not exact.
- *Results loaded from parameters* (`ir.Func.ResultFrom`): `return
  p.lineComment` is local only if what `p` reaches is; the caller asks
  that of the argument, its group or its own bits (`resultFrom`), as it
  does of its own loads. Only groups that are solved count
  (`solvedGroup`).

What it gives: 442 allocations of `parser.go` have a tag (276 at the
start of the day). The suites' counts have not moved, and the parser's
tree is still not local: 83 of its functions may store what their
callers do not know. An experiment that ignores what is shared only for
a type, which is not sound, gives the same 83, so that is not the next
thing. What binds is that the parser's own fields (its comment groups,
which are loaded from `p`) are stored in the nodes: a store's place in
one function legitimately reaches every caller of it, which in the
recursive batch is every function, as "what `p` leads to is stored
there". A group of `p` then needs the place of that store, in another
function, to be local, and nothing says that it is.

**What a function of the batch stores, and in what** (2026-11-22,
last): that diagnosis was of the wrong functions. Following the
functions that become dirty in the first round of `solveGroups`, and
not those that only call them, gave five causes. For each, an
experiment that was not sound measured first whether it mattered.
Three did, together and not alone. Each now has a sound rule:

- *A store through a variable that has a group of its own*
  (`parseInterfaceType`: `f := p.parseMethodSpec()`, then
  `f.Comment = p.expectSemi()`). What is stored there is local only if
  the variable's group is (`storeThrough`: the group's condition), and
  that group's condition has the bit of each parameter among its
  members. So such a store says nothing new to the caller, whatever is
  stored, unless it comes from where the graph does not follow
  (`storeRoots.qGrp`, `sGrp`).
- *Another argument passed to a function of the batch*
  (`parseMethodSpec` passes `name0`, a result of `parseExpr(p)`, to
  `parseParameterList`). The call sets that argument's bit only if the
  caller knows all that it reaches (`callBits`). So what matters is not
  whether the function stores in it at all (`StoresInto`), but what it
  stores that its caller does not know (`DirtyInto`). What it passes on
  to functions only known when the program runs (`typ0.Pos()`) becomes
  a condition of the groups that have the argument (`pendingStores`)
  and of the caller's parameters (`StoreLinks`). Such roots are now
  evaluated again in each round, as those of the caller's own
  parameters were.
- *A parameter that is assigned* (`typ0 = nil` in `parseParameterList`)
  is still a member of a group as the argument that was passed. What is
  assigned to it is a member of its own.
- *A result that is also stored in what a parameter reaches*
  (`p.imports = append(p.imports, spec)`, then `return spec`). The
  caller is told by `ResultFrom` as well as by `ResultDeep`, and asks
  the same of the argument either way (`knownStored`).
- *The result of a function of the batch* that is loaded from, or also
  stored in, what an argument reaches: the condition takes the bits of
  the caller's parameters that the argument is derived from
  (`batchResultFrom`), as `resultFrom` does for a function of another
  batch, instead of being bad.

What it gives: 27 of the parser's functions may store what their
callers do not know, against 83, and the recursive descent is clean but
for `parseTypeSpec` and `parseGenericType`. `TestSharedRecursiveStores`
has the shape: a store through a result, a result passed to another
function of the batch that stores in it, and a result also kept in the
parser.

Two things are left, and the second is a design question:

1. *Loaded from one parameter, stored in what another reaches, by a
   function of the batch* (`recFill(p, it)` doing `it.note = p.note`;
   the parser does it with its comment groups). The walk from the store
   climbs into the caller and leaves a root of the callee there, which
   the caller cannot read ("stored where only its statement can tell").
   A fact "what parameter j reaches is stored in what parameter k
   reaches" would replace that climb at the caller, but the caller's
   graph then needs edges that only the callee's walk finds: the batch
   would be solved again until nothing changes.
2. *Nothing in the parser is local when the program runs yet.*
   `ParseFile` passes no bit for `p` ("nobody knows all that it
   reaches"), because `p` holds the `*token.File`, which is shared, and
   a bit says that everything the argument reaches is local. The comment
   groups need `p`'s bit, and the nodes that hold them need theirs.
   Allowing a typed exception in the bit ("all but the values of type T,
   which nobody stores in under it") is not sound as it is: a function
   that does not know that T is shared could store a local object in
   one. What the census pointed to fits instead: the bit says that the
   objects which the callee stores in are local, not everything that
   the argument reaches.

**What a bit says: the objects that are stored in** (2026-11-22, the
user: "Yes change what the bit claims"). A parameter's bit no longer
says that everything the argument reaches is local. It says that every
object reached from the argument, of one of the types that the function
may store a pointer in through it, is local. Those types are the
parameter's store types (`ir.ParamShare.StoreTypes`; `StoreKnown` false
means any type, which is also what a function says that nobody
analysed).

A function's store types for parameter k are the types of what it
relies on bit k for:

- *Its own stores* through a path from the parameter, or from a
  variable derived from it (`storeThrough`): the type of the memory
  written, which is the pointer's element, or the slice's element, or
  the map. An allocation that is stored there is tagged with the bit,
  and so is what another parameter gives that is stored there.
- *A function that it calls* and passes the parameter to as itself, with
  its bit (`callBits`), or a function that stores another argument, or
  its results, in what the argument reaches (`ParamShare.Deep`,
  `ResultDeep`: `deepHolesOf`): that function's store types for the
  argument. For a function of the same batch, they are solved
  together.
- *A group* whose condition is used, which has the bit among its own:
  the group's need. A group's need is what its user stores in. For an
  argument of a function of another batch, that is the function's store
  types for it (`argGroupsOf`). For the variable of the function's own
  stores, it is their types (`varGroup`).

A function only known when the program runs says nothing of its store
types. So a call of one no longer passes the caller's own bits for an
argument derived from its parameters. A group whose need is not known
gives no tag if it needs the function's own bits. A mix that needs them
is not local.

At the caller, a group checks only the members that may be, or lead to,
memory of a type in its need (`relevant`). An allocation is relevant if
its object may hold such memory. A value is relevant if it may lead to
such memory. Members that are not relevant may be shared, may be stored
where nobody can tell, or may be the results of anything. What may be
stored in them later still counts: a member passed to what may store in
it something that the caller does not know is still dirt, since what
that stores may be of a type in the need.

The parser's `p` holds the shared `*token.File`, and the parser stores
nothing in a File through `p`. One more rule was needed for that.
`(*File).AddLine` stores what its receiver reaches back in the receiver
(`f.lines = append(f.lines, …)`, `ParamShare.Via`), and a caller took
that for a store through its argument, `s.file`, with the scanner's
bit. But `AddLine` shares its receiver's object itself (`Share` 1),
and what is stored in a shared object must be shared. So what such a
store stores is now shared at the caller as well, and the store records
no store type (`storeThroughSharedArg`). Its flows stay as for any
store. A first version sent them to the shared heap instead. Then the
variable `&x` names, or a tracked allocation's contents, no longer
had what was stored in them, and `log`, `net/http` and others
miscompiled (`log.Println` wrote nothing). The sharing oracle cannot
see that kind of bug; the tests of the standard library did.

As built (`escape/storeset.go`, `ir.TypePath` for export data;
`-m=4` prints "stores through its parameter k in [...]" and every
reliance):

- `TestSharedNarrow`: a holder that points to a shared object is passed
  with its bit to a function that appends to the holder's list. All the
  items are local (14 objects). Before, the holder's group had the
  shared object, and no bit was set.
- The parser: what `parseFile` stores in through `p` is
  `[parser scanner.ErrorList *scanner.Error *ast.CommentGroup
  *ast.ImportSpec]`, without the File. `ParseFile` still passes no bit
  for `p`: `parseFile` passes the tree to `resolveFile`, which may store
  what its caller does not know (`*ast.Object`s) in identifiers that
  `p.imports` reaches too. An `Object` has fields of type `any`, so no
  type says what it does not lead to. That holds even with
  `SkipObjectResolution`, which only skips the call at run time. What
  binds the parser now is the resolver, as before.
- The suites' counts did not move (go/printer 5263, go/types 101417,
  net/http 41944, encoding/json 2161), and none published a local
  object.

**Toward `ParseFile`** (2026-11-22, later). An experiment removed the
`resolveFile` call from `parseFile` (an overlay, not a change to the
package). `parseFile` was then clean, and what still kept `ParseFile`
from passing `p`'s bit led to these changes:

- *Pointers from where the graph does not follow have types*
  (`unknownSrcOf`). A group fails on one only if its type may lead to
  what the group's user stores in. The address of a global is a
  pointer to the global's type.
- *A member that is shared only for a type* (`shareOnly`: it holds the
  shared `*token.File`, and is not shared itself) fails a group only if
  that type may lead to what the user stores in.
- *A junction of flows* (`teeHole`'s temporary, which has no type) is
  no member that matters by itself: what flows through it is.
- *A store in an object that the function shares itself, of what that
  object reaches* (`AddLine`'s `f.lines = append(f.lines, …)`), shares
  nothing new: what a shared object reaches is shared already. Only
  what another argument gives is shared there.
- *A bug in the first version, now fixed.* A variable, or a value on
  its way, is memory of its own type too, not only what it leads to.
  `Date`'s `t` is a `Time` that `t.setLoc(loc)` stores in. The first
  version counted only what `t` leads to, dropped it from its group,
  and with it the fact that `t` is returned. The condition then said
  "local" with no bit at all, and `FixedZone`'s `Location` stayed local
  in a `Time` that a global holds. An unknown pointer in the same group
  hid this until the unknowns had types; the sharing oracle over the
  standard library's tests caught it (`time`, `encoding/asn1`,
  `encoding/json/v2`).
- *Tried and dropped:* judging members by the way the group reaches
  them, through relevant members only. It assumed that a group reaches
  its members only through other members, which is not so.

`ParseFile` still passes no bit for `p`, for two more reasons. The
closure that `init` gives the scanner (`eh`) holds `p` and is stored in
`p.scanner`. That store of `p` in its own object is loose
(`ParamShare.ViaDirect` false), so the typed walk shares everything `p`
reaches. And `src`, an `any`, is in `p`'s group through `text :=
src.([]byte)`, and `readSource` may store in what `src` reaches (an
`io.Reader`'s `Read`).

### Next

0. What `fmt` does with its arguments. Done on 2026-11-21:
   `internal/abi.NoEscape` is trusted not to share its argument (the
   user's decision: only the standard library can call it, and its
   conversion to an integer and back counted as showing the address to
   everyone, which shared whatever reflect looked at); a string that
   reflect loads through a converted pointer is not memory made into a
   string (`typedByConstruction`); `%p` prints
   `internal/abi.Address(p)`, an integer of an address that exposes
   nothing, so that the checks refuse to make a pointer of it.

   Then, for `internal/fmtsort.Sort`, which prints a map's keys in
   order: its comparison compares `internal/abi.Address`es; reflect's
   functions that iterate over a map are `//go:localargs`, a word of
   the standard library's for a function that shares nothing of its
   arguments whatever its body seems to do (they call the runtime's
   map, whose code the graph does not follow); and a call of a variable
   in a function with type parameters, of a function whose signature
   has one, reads the word of a key with `?` for the types with a
   shape, which the linker fills in from every class that the key may
   stand for (`unify`). A parameter may have 16 links (`ast.Walk`'s
   node has 11), and the linker writes one bit for each argument, set
   if a function of the class may share it, so that a link is one test.
   The links are exported in an order that does not depend on how the
   graph was walked. A store through `&p.f` that a function is given is
   a store in what `p` points to.

   `fmt` and `ast.Walk` then share nothing of what they are given, and
   the nodes of `go/parser` are still not local. What is left is of
   another kind: `(*resolver).declare` stores a parameter (a node) in an
   object that it reaches from another parameter (`ident.Obj.Decl =
   decl`, with `ident` out of a slice). Only a store through a parameter
   itself is followed (`ParamShare.Via`); of a deeper one nobody knows
   which object takes the pointer, and it may be a shared one. And the
   resolver is called through `Visitor.Visit`, a call that passes no
   bits.

   `-gcflags=-m=4` prints every function that shares an argument where
   it is called (`shares its argument`), and what in a function shares
   a parameter that nothing else explains (a store through a pointer
   that is not a parameter, a container that leads to what is shared,
   too many links). Those lines are printed when the package is
   compiled, not when the build cache has it: use `go build -a
   -gcflags=pkg=-m=4` with a `GOCACHE` of its own.

   Also: reflect's allocations.
1. Callees that are parameters: `each(head, func(it *item) {...})`
   makes what `head` leads to shared, since `each` passes it to a
   function it does not know. `each` could say "what `head` leads to
   is argument 0 of `f`" (as `ParamShare.Via` says "stored through"),
   and a caller that passes a function literal or a named function
   would follow it into that function, which is in its own batch.
   Also for closures: an allocation in a closure that flows to a result
   of the function around it needs that function's bits (now "returned
   by another function": not local).
2. Results in a caller's buffer (Phase G, `maybeInPlace`) are shared
   when the buffer is nil: pass the tag.
3. `P.s = append(P.s, x)`: x is tested against the old array, nil the
   first time. A nil array could take the tag of `P`.
4. A variable that is assigned once and in scope at the allocation as a
   whole-function container (needs scopes in the graph).
5. Strings, `convT*`, closures.
6. `unique.Make` of a string gets no bits (an SSA rule needs the call to
   follow the conversion of its argument).

### The dynamic vectors as first planned



A location in the escape graph that is a **dynamic root** stands for a
container that is only known at run time. It has no `attrShares`; the
solver records, on every location that flows to it at any depth, that it
does (a small set per location). At the end an allocation with a static
mark is shared; one with only dynamic roots that can be evaluated where
it is allocated is local if all of them say so (the tag is computed);
any other root makes it shared.

1. **The container of a store** in the statement that allocates:
   `p.f = &T{}`, `*p = new(T)`, `s[i] = make(...)`, `m[k] = v`,
   `p.f = append(p.f, x)`. The root is "`P` points to a local object" for the pure path `P`
   (names, fields, derefs, no calls) that the store goes through. It can
   be evaluated at an allocation that is in the right-hand side of that
   statement, since nothing between the allocation and the store changes
   `P` (calls are hoisted before by order). For any other value that
   flows there the root is shared.
2. **Elements appended**: the container is the array. Local if the old
   array is (the old pointer's page: then everything the slice flows to is
   local, so the new array is too); for a nil slice, as the append itself
   is decided.
3. **A parameter that is never assigned** is a root for every allocation
   of the function, not only in the statement.
4. **Results**. What is only returned is the caller's to decide. The
   caller says so with the `outBuf` that Phase G already passes for a
   pointer result (a sentinel: "in the heap, but local"); other results
   (strings, slices, structs) need a bit that every function with such a
   result reads or clears on entry (a field of g set right before the
   call), forwarded by `return f(x)` and the wrappers.
5. Maps: tag `makemap`; the tables are allocated as the map header is.
   Strings (`concatstrings`, `slicebytetostring`: the buf argument can
   carry the tag), `convT*`, closures.

A stack variable whose contents get shared must then be in the shared
heap ("moved to heap" for a new reason), since a callee storing in it
only sees a stack address. This is the cost of the design for
`var b strings.Builder; ...; ch <- b.String()`.

### Then

- Guards become the test of the page inline: a local object, no lock;
  else the runtime (which still says "not shared" for stacks and C
  memory).
  `sharePages`, the store barrier, the publish walk and the per-object
  bit stay only under `-d=sharecheck` as the witness.
  Not before most objects are local: with the page test alone, every
  store of a slice, string or interface in an object that is not local
  takes a lock, and today the publish machinery spares the ones that
  were never handed over. In the tests of `go/types` and `net/http`
  1 to 2% of the objects were local on 2026-11-19 (the constructors'
  results end in maps, interfaces and closures), so the order is: more
  objects local first (maps are in; boxes of `convT`, closures, callees
  that are parameters), then the guards.
- Fast paths for local allocation (size-specialized, tiny).
- Exposed addresses: `exposeptr` of a local object must be refused or the
  conversion made a static sink everywhere (now only in escape analysis).
- Freeing a goroutine's local memory when it exits or is collected:
  needs to know the goroutine of a local span (spans owned per
  goroutine, or a list per goroutine).
