# Units: files of a package that are compiled by themselves

A Go package is compiled as one thing: a change to one of its files
compiles all of them again. That is the right cost for packages people
write. It is the wrong one for a package that `cmd/cc` writes from a
large C or C++ program, where the package is the whole program: Godot's
core alone is 60 MB of Go that took a minute and a half to compile, for
any change.

A *unit* is a file of a package that the compiler compiles by itself and
whose object the go command's cache keeps. `cmd/cc -units` writes one
for each C file ([cc.md](cc.md)). A build compiles the units that
changed, several at a time, and takes the objects of the rest from the
cache.

| Godot (files) | one package | units, from nothing | units, one file changed |
|---|---|---|---|
| core (178): translate | 28 s, 15 GB | 22 s | 1 s |
| core (178): compile and link | 86 s | 70 s | 4 to 7 s |
| core and servers (311): translate | 128 s | 75 s | |
| core and servers (311): compile and link | 203 s | 96 s | |
| core, servers and scene (649): translate | (out of memory) | 100 s | |
| core, servers and scene (649): compile and link | | 167 s | |

(On 32 cores, 2026-11-28. The one-package numbers are of the same day's
toolchain.)

## What a unit is

A file is a unit if the line `//go:unit` is the first of the file, or
the second after one line of comment (`// Code generated ...`). The rest
of the package's files, at least one, are compiled together as ever: the
*root*.

The compiler compiles a unit as a package of one file (`-unit`), with
these differences:

- **Its functions and variables are the package's, by name.** A function
  the unit declares without a body, or a variable it declares, may be
  defined by another unit, or by the root; the linker binds the name.
  A variable that several units declare is one variable: the linker
  keeps the declaration that has data, or one of those that have none.
  A function that two units define is an error, unless both say
  `//go:dupok`: then each unit may inline its own and the linker keeps
  one. That is C++'s rule for an inline function, and what the
  directive is for.
- **Its types are the package's, by name.** Every unit declares the
  types it uses; the units' declarations of a name must be the same,
  and are one type to the program. A struct declared as
  `struct{ _ c23.Incomplete }` is a type the unit has only the name of
  (a class that the C file only declares): the unit may have pointers
  to it, and the unit that declares the struct in full, or the root,
  gives the type.
- **What it says of another unit's is checked by who made the units.**
  The linker binds names and looks at no types: a unit that declared
  another's `char *` as an integer would have a pointer that nothing
  gave it. cmd/cc's root compares, for every function and object that
  more than one unit declares, the types that the units give it, and
  the members of the structs of C's that those types name, as far as
  their pointers lead (`unitsAgree`): units that do not agree are not
  made into a package. A struct that one unit has only declared is the
  other's. The virtual functions of a class of C++ are compared the
  same way, for every unit that calls one or has a table of them: they
  are the methods of one interface of the package's. Two descriptions
  that differ are one where neither unit can make a pointer of what
  the other wrote: structs of numbers that are as large (FreeType's
  own declaration of a struct of HarfBuzz's has integers where
  HarfBuzz has unions of them); an object that one unit declares as a
  struct of numbers no larger than the struct of numbers that another
  defines it as (ICU's data, declared as its header); a class with no
  name, or a lambda's, in the type of a function with external
  linkage, which each unit has its own of and which is compared by
  its members, as a struct of C's is. A struct that is declared
  inside a struct of C's is C's too, to a unit of C++. And an
  instance of a template with a class of an unnamed namespace for an
  argument is the unit's own function, as the class is its own class:
  no other unit's is called for it. What is not compared yet: a struct that a unit declares and
  another defines is a `*c23.Void` to the first, so the first may pass a
  pointer to anything where the second takes a pointer to the struct.
- **It initializes nothing.** A unit may not have an `init` function or
  a variable whose value Go computes when the package starts. What a
  unit has to do first is in functions that the root calls.
- **Little is known of what it does not define**: a call to another
  unit's function is not inlined. Only what a unit defines itself,
  which `//go:dupok` functions are, is inlined. This is what separate
  compilation costs: Godot's core benchmark runs 17% more instructions
  as units than as one package (11.1G for 9.5G), before escape
  analysis across units (below).

## Escape analysis across units

What escape analysis finds of a unit's functions is known to the units
that call them. Before the units are compiled, each is analysed by
itself (`-unitsum`): the compiler stops after escape analysis and
writes, for each function that the unit defines, its parameters' notes
(what it keeps of what it is passed, as export data says of an imported
function), and the names of the functions that the unit declares. Each
unit is then compiled (`-unitesc`) with the notes of the functions that
it declares, which escape analysis takes as those of imported functions:
a local whose address is passed to another unit's function that does
not keep it stays on the stack, where it went to the heap before.

In the first step a call to another unit's function is still taken to
keep everything, so what is written of a function is more than it
keeps when it is compiled with what is known of its callees, never
less: the notes are true of the function that is compiled. They are
used only where the unit's declaration has the same parameter types as
the definition. Only the notes are passed on, not what the fork's
analyses of sharing say of a function (a function with a body that is
not known is as before for those).

The summaries are kept in the cache beside the objects (`.esc`), under
the key of the unit's file. The key of a unit's object is that of its
file and of the notes of the functions that it declares: a change to a
file whose functions keep what they kept before compiles that unit
alone; one that changes what a function keeps compiles the units that
call it too. `-d=nounitesc=1` compiles the units without the step.

In Godot's export template (2,453 units) the step adds little to a
build from nothing (10 minutes, as before). A game's run takes 132.2G
instructions for 140.3G and 7% less CPU time; the engine benchmark's
node part is 10% faster, its UI part 3.5%, physics about 4%. GDScript
calls are unchanged.

The object of a unit depends on that file, the compiler and its flags,
and the build ids of the packages that may be imported: under a key of
those it is kept in `$GOCACHE/gd-units`, which `go clean -cache`
removes. The units' objects follow the root's in the package's archive.
`-gcflags=-d=units=1` prints how many were compiled.

Nothing in the go command changes: it sees a package whose compilation
is fast when little has changed.

## Why not packages

The same could be had by making each C file a Go package, with
`//go:linkname` for the references that packages may not have (C files
refer to each other in circles). Two hand-written packages were linked
that way first, and it works. It needs the same of `cmd/cc`, and of the
compiler only `//go:dupok`; but every type would be a different Go type
in each package, which the run-time checks of C's memory compare by
their identity before anything else (what the other comparison would
cost was not measured), and the Go would be full of directives that say
what the package clause already says here.

## What is not done

- A unit's dependencies are the build ids of everything the package may
  import, not of what the unit imports: a change to any of them compiles
  every unit.
- The cache is trimmed by size alone: when the objects take more than
  10 GB (`$GDUNITCACHE`, in megabytes), those used longest ago are
  removed.
- Inlining across units, and what the fork's analyses of sharing find,
  are not passed between units. The summaries of the first step take
  every call to another unit's function to keep what it is passed; a
  second round of them would know more of functions that pass their
  parameters on to another unit's.
