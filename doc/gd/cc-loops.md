# C's loops: a range is checked once

`cc.md` ("The checks in the compiled code") says what is checked where a
pointer of C's is made: that it is in its object, and that the words
there are what its type has. In a loop over an array that was a
comparison for each element and each pointer, with the values that it
needs spilled around the calls it may make. The pass `c loops`
(`cmd/compile/internal/ssa/cloops.go`) asks once, before the loop, about
all of the elements that the loop comes to, and runs a copy of the loop
that has no checks for as many iterations as the answer covers.

It removes checks that repeat one that was made. None is removed because
it is likely to pass.

## What an element cost

The inner loop of a matrix product, `c[i*n+j] += t * b[k*n+j]`, was 110
instructions for each element, five of them the program's own:

| What | Each element | Does it change in the loop? |
| --- | --- | --- |
| the pointer that the index is added to, less its tag bits | 9 instructions, for each pointer | no |
| the index: a multiplication, an addition, a sign extension | 4 | by the same number each time |
| is the result in the object | 4, and a call that keeps the registers | the bounds do not |
| does a double fit there | 3 | the same |
| are the words claimed for no pointer (for what is stored) | about 20, a load of the classes among them | only if memory is claimed again |
| loads and stores of what is spilled | about 30 | |

## The shape

    before the loop:
        N = the iterations that every check below is known to pass for
        if N < 8: go to the loop
        for d = 0; d < N; d++ { the body, without those checks }
        go on in the loop, at the iteration that is next
    the loop: as it was, with every check

- **The loop itself stays**, whole. What the copy does not cover, it
  does: a range that is not in the object, words that are not claimed
  yet, the last step of a pointer to the end of its array (whose result
  has the bit `cEnd`). So a wrong program stops at the element at which
  it stopped before, having done what it did before that.
- **A loop whose length is not known** (`while (*p)`), or that has
  another way out, is asked about 128 iterations at a time where the
  words are looked at: the copy comes back to the question, and a search
  that ends at once has not paid for the whole array.
- **A loop that ends early** (`while (*p)`, a `break`) leaves the copy
  where it would have left the loop. N is how far the copy *may* go,
  not how far it will: nothing is asked of the program that it would
  not have done, so an array that is shorter than the loop's bound does
  not stop a program that breaks out in time.

## What is proven

A check of the loop is left out of the copy if its pointer is
`q0 + d*s` in the d'th iteration, s being the same in all of them. The
passes before this one have not moved anything, so that is read off the
values: a phi of the loop's header that every way round adds the same
constant to, and what is made of one by additions, multiplications by
what does not change, and conversions.

- **In its object.** With off, where q0 is in the object, and lim, the
  offset from which it does not fit (`c23Header`'s, which is asked where
  it was asked before): N is at most `(lim-1-off)/s + 1`, or `off/-s +
  1` for a loop that goes down, and 0 if q0 is not in it.
- **The index does not wrap.** An `int` index is extended to 64 bits
  after it is computed. N is at most the number of steps until it would
  pass the largest (or the smallest) `int`; the same for each extension
  of a narrower type.
- **The pointer has no bits.** A pointer that is stepped and begins
  with a tag, `cEnd` or `cPoison`, makes N 0: the copy computes with
  addresses, and a pointer that faults must go on faulting.
- **Aligned**, if the check asks for it: q0 is, and s is a multiple.
- **The loop's own condition**, if it compares such a value with one
  that does not change, and nothing but checks comes before it: N is at
  most the iterations it lets through, so the copy does not make the
  comparison, and a loop of a few iterations is left as it is.
- **What the loop loads** (`h->a[i]`, `i < h->n`) does not change if
  nothing in the copy stores or calls. It is loaded once, before the
  copy, if every iteration comes to the load and the first is known to
  be made. The checks of the address that it is loaded from are made
  before it is: a pointer that the program could not have loaded is
  never in a register of the copy.

`N` is 64 bits and is computed with no step that wraps, from numbers
that were compared first.

## The words

Bounds do not change while an object is alive. What its words are
claimed for does, so a check that asks for that is left out only if:

- **every word in the range has the class now** that the check lets
  through (`runtime.c23Run`): claimed for no pointer, for a pointer
  to anything, or for just what a type with pointers has there (with the
  ids of the types; not for a type with a union, whose conversion may
  give another pointer). A word that nothing claimed ends the range, since another
  thread may be the first to claim it, and that takes no pointers away;
- **what is stored is not a pointer to anything**. A word for one may
  be narrowed to a pointer of a type by another thread, which takes no
  pointer away, and what is stored there from then on is to be one of
  the type: that check stays. So does the one of a store of bytes;
- **nothing in the loop can claim memory**: no call, no check whose slow
  path claims, no store of bytes that is still checked;
- **the pointer that the copy computes from is one that a repair
  takes away**. A claim of a word that has a class stops the world and
  makes the pointers that were converted before into ones that fault
  (`crepair.go`). The copy has one, to the first element of its range,
  which `c23Run` returns as an `unsafe.Pointer`. The goroutine can only
  be stopped where it was preempted, between two instructions: then
  the pointer is in a register, or in a slot of the frame that says
  `unsafe.Pointer`, and is taken away in both. Each element's address is
  computed from it, so the next access faults, as one through any
  converted pointer does.

Where only bounds are asked, for what is only loaded, the copy may have
calls: the pointer it computes from is typed as a pointer to a byte,
which a repair leaves alone, as it leaves the loop's.

## Pointers that are looked at again

A pointer that is loaded through is first asked whether it has the bit of
one that nothing is loaded through, and converted again if it does
(`c23.Firm`, [cc.md](cc.md)). That is a call that may claim memory, with
which no other check of the loop could be left out. In the copy it is left
out: the pointer of the first iteration is looked at before the loop, and
one that steps must also be one that another left-out check covers in every
iteration, or a phi of the header that begins without the bit. What is
loaded before the loop through such a pointer is loaded after that look.
Tests: `testdata/unsafe/loop_firm*.c`.

Firm gives the pointer that it is given, or that converted again, so what is
loaded through two of them is loaded through one pointer: `cSameLoads` takes
an address and a memory back through Firm as through any other check, whose
call it is. Without that each use of `v->r` was a pointer of its own that was
looked up (`c23Header`): an interpreter that calls its instructions through
pointers took 3.5 s, where it took 2.4 before Firm. It takes 2.7.

## What may go wrong, and why it does not

- **`free` or `realloc` in the loop, or in another thread.** `free` ends
  nothing (the collector does, and the pointer that the copy has keeps
  the object), and `realloc` makes a new object: no object of C's
  changes its size after `malloc` returned it.
- **A variable of the stack, and a stack that moves.** The copy has
  pointers, which are moved with the stack, and offsets, which do not
  change. A stack is not moved where a goroutine is preempted between
  two instructions.
- **The collector between the check and the use.** The pointer to the
  first element is into the object, so it keeps it.
- **No iterations.** N is 0.
- **One past the end.** A step that gives the pointer to the end is not
  in the object: the loop does it, and gives the pointer its bit.
- **A pointer that is loaded in each iteration** where the loop stores
  or calls is not known not to change: its checks stay.

Two holes that were there before had to be closed for this to be tested
with threads, since they let through what a mistake here would. A
conversion that claimed words and was still in the runtime when another
thread claimed them again gave its caller the pointer all the same
(`checkptrConvC1` asks again now if the world was stopped meanwhile);
and a word that is claimed again for a pointer may have been stored to
between the claim and the stop (`cReclaimed` looks at it after). An
integer was used as a pointer in a third of the runs of
`testdata/unsafe/loop_thread_forge.c`, and is in none.

## The size of it

A loop is there twice if it is copied, so it is not copied if it has more
than 400 values or 48 blocks, if no check of it can be left out, or if it
has other loops in it. `-d=cloops=1` turns the pass off, and `-d=cloops=2`
says of each loop what was made of it.

## What it is worth

Instructions for each element of loops over 1000 (perf stat, amd64):

| Loop | gcc -O2 | checks off | before | now |
| --- | --- | --- | --- | --- |
| `for (p = a; p < a + n; p++) s += *p` | 3 | 8 | 240 | 7 |
| `while (*p) s += *p++` | 5 | 6 | 39 | 9 |
| `c[i] = a[i] * 2 + b[i]` | 7 | 8 | 144 | 8 |
| a column of a matrix | 3 | 8 | 45 | 11 |
| members of a struct, `p != e` | 8 | 9 | 68 | 16 |
| `s += h->a[i]`, `i < h->n` | 5 | 10 | 129 | 7 |
| `h->e[i].name`, a struct with pointers | 9 | 14 | 755 | 59 |
| `if (a[i] == x) return i` | 5 | 8 | 44 | 8 |
| `while ((*d++ = *s++))` | 5 | 7 | 107 | 33 |
| `h[b[i]]++` | 5 | 6 | 101 | 60 |

The last two keep a check for each element: of a byte that is stored, and
of an index that is loaded. Nothing is gained in code without a loop.

What got slower is a loop of less than 8 iterations, by 10 to 40
instructions for each time that it is begun (6% for a loop over structs
with pointers), and a loop that ends early after a few: a search is asked
about before it is known that its first element is the one. That is 40
instructions if it only loads, and 400 if it stores too, once; it is made
up for by the third element and by the fifth.

SQLite has 1001 loops with checks: 507 are copied, 434 have no check that
can be left out and 54 are too large. It is 4.5% larger for it and takes
10% more instructions to compile; Lua is 0.8% larger. What keeps a check
most often is a pointer that the loop loads and might have changed
(`s->a[i]` where the loop stores or calls), and next a pointer that steps
by another amount each time.

## Calls through a pointer

A call through a pointer to a function asks what the pointer is to and
whether that is of the type of the call (`c23.Typed`). On linux/amd64 the
pointer that C has is the address of an entry point that native code can
call, and its number is that of the function in a table
(`callbackFuncAt`); elsewhere it is the address of the descriptor. Both
are asked first and without a call. Nothing is remembered that can become
wrong: an entry point is given to one function before C has its address
and to no other after, a descriptor that was found to be one is kept by
the table that says so, and neither the functions of a descriptor nor
their types change. The type is compared at each call.

Nothing is remembered at the call itself: a program that has one call for
many functions, as an interpreter does, would find another there each
time, and one more word at every call is one more line of the cache.

Most of the rest of such a call is what the function does first, which is
to look up the pointers that it was given: `c23Header` asks whether the
page is one that it has before anything else, since a pointer with a bit
and an address of the stack are of no page that it keeps.
