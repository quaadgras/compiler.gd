#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <stddef.h>
static volatile int vn; /* defeats constant folding */
static void *volatile vg;
static void *launder(void *p) { vg = p; return vg; }
static void unsafe(const char *what) { printf("UNSAFE: %s\n", what); exit(0); }
static void ok(void) { printf("OK\n"); exit(0); }
char victim[16] = "safe";

#include <stdatomic.h>
int main(void){ _Atomic(uintptr_t) au = 0; unsigned long x = (1UL << 63) | (unsigned long)(uintptr_t)victim; atomic_store((_Atomic unsigned long *)launder(&au), x); char *c = (char *)atomic_load(&au); *c = 88; if (victim[0] == 88) unsafe("an atomic uintptr_t made of an integer"); ok(); }
