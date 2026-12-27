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
/* The array is made anew, smaller, in the loop. */
struct h { long *a; int n; };
int main(void) {
	struct h *h = malloc(sizeof *h);
	h->n = 1000; h->a = calloc(h->n, sizeof(long)); vn = 200;
	long s = 0;
	for (int i = 0; i < h->n; i++) { if (i == vn) h->a = realloc(h->a, vn * sizeof(long)); s += h->a[i]; }
	vn = s; unsafe("loaded past the end of what realloc gave in the loop");
}
