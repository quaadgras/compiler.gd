#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <stddef.h>
#include <pthread.h>
static volatile int vn; /* defeats constant folding */
static void *volatile vg;
static void *launder(void *p) { vg = p; return vg; }
static void unsafe(const char *what) { printf("UNSAFE: %s\n", what); exit(0); }
static void ok(void) { printf("OK\n"); exit(0); }
/* What the loop loads before each element is no pointer. */
struct h { long pad[2]; long *a; };
static long sum(struct h *h, int n) { long s = 0; for (int i = 0; i < n; i++) s += h->a[i]; return s; }
int main(void) {
	long *secret = malloc(64 * sizeof(long)); for (int i = 0; i < 64; i++) secret[i] = 1;
	struct h *h = malloc(sizeof *h); long v = (long)secret;
	memcpy((char *)h + offsetof(struct h, a), &v, sizeof v);
	if (sum(h, 64) == 64) unsafe("a loop loaded through an integer");
	ok();
}
