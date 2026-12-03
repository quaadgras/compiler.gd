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
int main(void){ char **pp = malloc(8); *pp = victim + 8; _Atomic long *ap = (_Atomic long *)launder(pp); atomic_store(ap, (long)(intptr_t)victim); **pp = 88; if (victim[0] == 88) unsafe("an atomic store of an integer over a pointer"); ok(); }
