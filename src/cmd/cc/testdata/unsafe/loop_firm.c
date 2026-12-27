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
typedef struct { long n; char *s; } A;
typedef struct { char *s; long n; } B;
/* p is made while the memory is a B's, and is used in a loop as an A's. */
static long sum(A *p, int k) { long t = 0; for (int i = 0; i < k; i++) t += p->n; return t; }
static void put(A *p, int k, long v) { for (int i = 0; i < k; i++) p->n = v; }
int main(void) {
	B *b = malloc(4 * sizeof(B));
	for (int i = 0; i < 4; i++) { b[i].s = victim; b[i].n = 1; }
	A *a = (A *)b, *p = a + 1;
	put(p, 64, (long)(victim + 1));
	if (b[1].s == victim + 1 && *b[1].s == 'a') unsafe("a loop stored a number where a pointer is");
	if (sum(p, 64) && b[1].s == victim + 1 && *b[1].s == 'a') unsafe("the same, later");
	ok();
}
