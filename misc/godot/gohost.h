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

#include <stdbool.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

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

// gohost_alloc is n bytes of memory that are zero, at a multiple of
// gohost_pagesize, or zero if there is none: the program's for as long as
// it runs (it keeps what it frees for what it needs next). n is a
// multiple of the page size, and is megabytes for the heap.
void *gohost_alloc(uintptr_t n);

// Nanoseconds: of a clock that only goes on, and since 1970.
int64_t gohost_nanotime(void);
int64_t gohost_walltime(void);

// gohost_thread starts a thread, which calls fn(arg) and ends when it
// returns. The result is zero if it did. (A stack of any size will do:
// the program leaves it for one of its own.)
uintptr_t gohost_thread(void (*fn)(void *), void *arg);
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
// The result is zero if it is not known.
uintptr_t gohost_cpus(void);
// A power of two, 4096 or more: what memory is asked in multiples of.
uintptr_t gohost_pagesize(void);

// Where the thread's own variables of C are (its thread pointer), for a
// system that does not keep it in the machine's register for it while the
// thread runs (arm64's TPIDR_EL0, which a program for the Switch finds
// empty and the system keeps for each thread): the program has the
// register be it, once for a thread. Zero where the register is it.
uintptr_t gohost_tp(void);

#ifdef _WIN32
// The offset, from where a thread's block is (the register GS), of a word
// that is the thread's for the program to keep (of an object of
// -buildmode=msvc, which is called once for it).
uintptr_t gohost_tls(void);
#endif

// What gohost.cpp calls as the program ends, if it is set, before the
// process does (it need not return).
extern void (*gohost_exiting)(uintptr_t code);

// What gohost_random asks first, if it is set: an engine's own source of
// bytes that cannot be guessed, which fills p and returns true, or
// returns false for gohost.cpp's (std::random_device, which is not such a
// source with every C++ library).
extern bool (*gohost_entropy)(void *p, uintptr_t n);

#ifdef __cplusplus
}
#endif

#endif
