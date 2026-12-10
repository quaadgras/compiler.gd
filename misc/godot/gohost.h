// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// What a GOOS=godot program of a machine's own instructions (GOARCH=amd64
// or arm64, -buildmode=clang or -buildmode=msvc) has of a system: the
// engine that the program's object is linked with defines these functions.
// (A GOARCH=thasm program calls the same by their numbers: see
// runtime/os_godot.go.) They are called on the stack of the thread, which
// has TLS as C has it.

#ifndef GOHOST_H
#define GOHOST_H

#include <stdint.h>

// go_main is the program: the engine calls it once, on the thread that
// the program's main is to run on, with a megabyte of stack or more. It
// does not return (the program ends with gohost_exit).
void go_main(void);

// go_callback calls a function of the program's that the program gave
// the engine a number for: frame is the function's argument (for a
// function of six words, those, the first of which is its result after the
// call). The engine calls it on any thread, in a call of its own by the
// program or not, once go_main has started the program.
void go_callback(uintptr_t n, void *frame);

void gohost_exit(uintptr_t code);
// fd is 1 or 2: the engine's output and its errors. The result is n.
uintptr_t gohost_write(uintptr_t fd, const void *p, uintptr_t n);

// Memory is in pages. access is 0 (the addresses are kept, and nothing
// is read or written), or 3 (read and written, zero at first).
// gohost_map at an address that is not zero is a request for it, which
// may give another; the result is zero if there is none.
void *gohost_map(void *addr, uintptr_t n, uintptr_t access);
void gohost_unmap(void *addr, uintptr_t n);
// The result is zero if the pages have the access from now.
uintptr_t gohost_protect(void *addr, uintptr_t n, uintptr_t access);
// The contents are not needed: the pages may read as zero from now.
void gohost_discard(void *addr, uintptr_t n);

// gohost_reserve has the n bytes at addr, and at no other address, be
// the program's to read and write: they are zero, and are memory only
// once they are written (most never are: n is a part of the address space
// that the program keeps for itself, far more than a machine has). The
// result is zero if it has them so. (For GOARCH=amd64: the shadow of C's
// memory, 16 TiB at 0x400000000000, see runtime/cshadow.go.)
uintptr_t gohost_reserve(void *addr, uintptr_t n);

// Nanoseconds: of a clock that only goes on, and since 1970.
int64_t gohost_nanotime(void);
int64_t gohost_walltime(void);

// gohost_thread starts a thread, with a stack of the size or more, which
// calls fn(arg) and ends when it returns. The result is zero if it did.
uintptr_t gohost_thread(void (*fn)(void *), void *arg, uintptr_t stack);
// gohost_wait returns when gohost_wake is called for addr, after ns
// nanoseconds (ns < 0: never), or for no reason; at once if the 32 bits
// at addr are not value.
void gohost_wait(uint32_t *addr, uintptr_t value, int64_t ns);
// gohost_wake has up to n threads that wait for addr go on.
void gohost_wake(uint32_t *addr, uintptr_t n);
void gohost_yield(void);
void gohost_sleep(int64_t ns);

// Bytes that cannot be guessed.
void gohost_random(void *p, uintptr_t n);
uintptr_t gohost_cpus(void);
uintptr_t gohost_pagesize(void);

#endif
