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
/* The pointer that the loop loads is past the end of what holds it. */
struct h { long *a; long n; };
static long sum(struct h *h, int k, int n) { long s = 0; for (int i = 0; i < n; i++) s += h[k].a[i]; return s; }
int main(void) { struct h *h = calloc(4, sizeof *h); for (int i = 0; i < 4; i++) h[i].a = calloc(32, 8); vn = 5; vn = sum(h, vn, 32); unsafe("a loop loaded a pointer past the end"); }
