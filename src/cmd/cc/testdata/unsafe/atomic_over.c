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
int main(void){ _Atomic long *p = malloc(sizeof *p); atomic_store(&p[vn + 1000], 5); if (atomic_load(&p[vn + 1000]) == 5) unsafe("an atomic past its array"); ok(); }
