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

struct K { virtual void take(void *p) = 0; };
static long *kept;
struct KI : K { void take(void *p) override { uintptr_t u = (uintptr_t)p; kept = (long *)u; } };
struct S { long x[4]; };
static __attribute__((noinline)) void mk(K *k){ S s; s.x[0] = 1; k->take((void *)&s); }
static __attribute__((noinline)) void user(){ volatile long y[32]; for (int i = 0; i < 32; i++) y[i] = 7; for (int i = 0; i < 4; i++) kept[i] = 0x5a5a5a5a5a5a5a5a; for (int i = 0; i < 32; i++) if (y[i] != 7) unsafe("a virtual callee kept a dead local's address through an integer"); }
int main(){ K *k = new KI; mk(k); user(); ok(); }
