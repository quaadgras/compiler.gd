#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <pthread.h>
static volatile int vn; /* defeats constant folding */
static void *volatile vg;
static void *launder(void *p) { vg = p; return vg; }
static void unsafe(const char *what) { printf("UNSAFE: %s\n", what); exit(0); }
static void ok(void) { printf("OK\n"); exit(0); }
static long sum(long *p, long *end) { long s = 0; do s += *--p; while (p != end); return s; }
int main(void) { long *a = calloc(64, sizeof *a); long *b = launder(a); vn = 1; vn = sum(b + 64, b - vn); unsafe("a loop loaded before the first"); }
