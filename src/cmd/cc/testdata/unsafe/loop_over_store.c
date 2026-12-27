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
static void fill(int *a, int n, int by) { for (int i = 0; i < n; i += by) a[i] = i; }
int main(void) { int *a = calloc(100, sizeof *a); vn = 103; fill(a, vn, 3); unsafe("a loop stored past the end, in steps"); }
