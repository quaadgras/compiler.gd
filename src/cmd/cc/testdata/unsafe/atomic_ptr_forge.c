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
int main(void){ _Atomic(char *) ap = victim + 8; long *lp = (long *)launder(&ap); *lp = (long)(intptr_t)victim; char *c = atomic_load(&ap); *c = 88; if (victim[0] == 88) unsafe("an integer stored over an atomic pointer"); ok(); }
