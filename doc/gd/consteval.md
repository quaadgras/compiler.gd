# Calls that the compiler runs

A call whose arguments are constants, of a function that does nothing but
compute its result, is run by the compiler, and its result takes its
place:

	func hash(s string) uint32 {
		h := uint32(2166136261)
		for i := 0; i < len(s); i++ {
			h = (h ^ uint32(s[i])) * 16777619
		}
		return h
	}

	var seed = hash("seed")          // a number in the data segment: no init code
	var table = makeTable(0xedb88320) // 256 numbers in the data segment

	func f() uint32 { return hash("hello") } // MOVL $1335831723, AX

It is an optimization, not a change of the language: `const x = hash("a")`
and `[hash("a")]int` are still errors, and a program behaves as it does
without it. The code is `cmd/compile/internal/consteval`; it runs before
inlining. `test/consteval.go` compares what the compiler computes with
what the program does (`test/consteval_reflect.go` for interfaces and
package reflect), and `test/consteval_fold.go` checks which calls it takes.

## 1. Which calls

- The callee is a function or a method (not a function value), has one
  result, and the result is made of numbers, booleans and strings: one of
  them, or an array or a struct of them.
- The arguments are constants, or conversions and composite literals of
  constants (`[]byte("abc")`, `point{1, 2}`, `any(3)`), or such calls
  themselves: in `len(split("a,b"))` and `mk(3).x`, the call is not
  replaced, since a literal cannot say a slice or a pointer, but the
  expression around it is.
- An argument may also be a variable of the function, or its address,
  when it holds what its declaration gave it, a constant. That is so
  when nothing assigns to it or takes its address and its value has no
  pointer (`n := 10; fib(n)`, `t := reflect.TypeOf(x); t.Size()`); when
  the call is all that uses it, in the loop that declares it
  (`a := point{1, 2}; f(&a)`, `s := []int{1, 2}; sum(s)`); and when the
  call is all that uses it but for assignments of constants to it and to
  its fields, before the call's statement in the same list of statements,
  which is what cmd/cc makes of a compound literal. `f(&point{1, 2})` is
  an argument made of constants.
- The call's value is used: a call that is a statement is left alone, and
  so are the calls of `go` and `defer`.

Whether the function "has no effect" is not decided by looking at it. The
call is run by an interpreter of the compiler's syntax trees, which gives
up, leaving the call as it is, when the call

- reads or writes a variable of a package;
- calls a function whose body the compiler does not have (assembly, a
  function of another package that is not inlinable), or a function value;
- uses a channel, a map, a function literal, `defer`, `go`, `select`,
  `goto`, a complex number, or `unsafe` other than as cmd/cc does
  (section 3);
- panics, or would: a division by zero, an index out of range and a nil
  pointer happen when the program runs, as before;
- has taken 2^20 steps, or is 2000 calls deep;
- has a result that a constant cannot say: an infinity, a NaN, a negative
  zero.

What a call does to memory that it made itself is its own business: it may
fill a buffer, append to a slice, build a list with pointers, and loop
over them.

`-d=consteval=2` prints each call that had constant arguments, with its
result or with why it was left; `-d=consteval=0` turns the pass off. It is
also off with `-N`, with `-l`, with coverage, and in package runtime.

## 2. Interfaces and package reflect

An interface's value is its dynamic type and its value, so conversions to
interfaces, type assertions, type switches, comparisons and calls of
methods are interpreted: `error` and `fmt.Stringer` values work, as long
as the method's body is there.

Package reflect is not interpreted, since it reads the type descriptors
that the compiler has yet to write. The interpreter answers its functions
itself, from the compiler's types, with what the descriptors will say
(`consteval/reflect.go`):

- `reflect.TypeOf` and `reflect.TypeFor[T]`, and of a `reflect.Type`:
  `Kind`, `String`, `Name`, `PkgPath`, `Size`, `Align`, `FieldAlign`,
  `Bits`, `Comparable`, `Elem`, `Key`, `Len`, `NumField`, `Field` (with
  the whole `StructField`), `NumIn`, `NumOut`, `In`, `Out`, `IsVariadic`,
  and `==`;
- `reflect.ValueOf`, and of a `reflect.Value`: `IsValid`, `Kind`, `Type`,
  `Int`, `Uint`, `Float`, `Bool`, `String`, `Len`, `Index`, `NumField`,
  `Field`, `IsNil`, `Elem`, `Interface`, `CanInt`, `CanUint`, `CanFloat`;
- `reflect.DeepEqual`, `Kind.String`, `StructTag.Get` and `Lookup`.

The type of an expression is known when its value is not, so
`reflect.TypeOf(x).Size()` is a constant for a variable `x` whose type is
not an interface, and so is `reflect.TypeFor[T]().Field(0).Tag.Get("json")`.

Not answered: methods (`NumMethod`, `Method`, `Implements`), `Set` and the
other ways to change a value, `New`, `Zero`, `MakeSlice` and the like, maps
and channels, and a `reflect.Type` in a variable that is assigned to again.

## 3. C and C++

What `cmd/cc` makes of C and C++ is Go, so their calls are evaluated as
Go's are: `fib(10)`, an instance of a template, a function that fills an
array of its own. The pointers of C are Go's, and the interpreter has what
cc writes for the rest (`consteval/cptr.go`):

- a string literal, `c23.String("...")`, is a pointer to constant data,
  which ends with a 0 and is not to be written: `hash("hello")`,
  `strlen("abc")` and `strcmp("abc", "abd")` are constants;
- arithmetic, `(*T)(unsafe.Add(unsafe.Pointer(p), n))`, moves a pointer by
  whole elements inside of what it points into, or to its end;
- two pointers into one object are compared and subtracted, which cc writes
  with `uintptr`;
- a void pointer becomes a pointer of the type it had again.

A pointer that leaves its object, a store in a string literal, and a
pointer read as another type end the evaluation, as a panic does.

Of the library, `malloc`, `calloc`, `free`, `memcpy`, `memmove`, `memset`,
`strlen` and `strcmp` are answered; the rest is run if its body is there.
What malloc returns has the type of the first pointer that it is used as,
and zeros; `memcpy` is between memory of the same numbers at the same
places, and `memset` to a byte other than 0 is of integers. `cmd/cc/testdata/programs/consteval.c` compares with gcc.

## 4. What is never run

- A function marked `//go:noinline`: it is how a program says that a call
  is to happen.
- Every call in the body of a `for b.Loop()` loop of a benchmark.
- A function that the compiler has an intrinsic for, whose body may not be
  what the machine does. A few of them are computed directly instead:
  `math.Sqrt`, `Floor`, `Ceil`, `Trunc`, `Abs`, `Float64bits` and the like,
  and `math/bits`' `LeadingZeros`, `TrailingZeros`, `OnesCount`, `Len` and
  `RotateLeft`.

## 5. The same results as the target

- Integers have the target's sizes (an `int` has 4 bytes for
  `GOWASM=gc,split`) and wrap.
- A `float32` is rounded after each operation.
- Where Go leaves a result to the implementation, the interpreter picks
  one that is allowed, or gives up: `x*y + z` is not fused; an append that
  must grow doubles the capacity; a float converted to an integer type
  that cannot hold it ends the evaluation.

## 6. What it costs

A call that is given up on has cost its steps for nothing. A function is
not tried again once an evaluation gave up for a reason that does not
depend on the arguments, and the calls that are given up on share 2^24
steps per package, after which the pass stops.

## 7. Not done

- Functions of other packages that are too big to inline: export data has
  no body for them.
- Generic functions (but `reflect.TypeFor`).
- Maps, function literals and function values, results with slices or
  pointers, package variables that nothing writes (tables).
- The rest of package reflect (section 2).
- C: `const` tables, the rest of the library, memory read as another type.
- A call whose result is not used could be removed.
