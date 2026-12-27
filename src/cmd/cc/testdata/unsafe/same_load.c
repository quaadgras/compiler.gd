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

/* A field that is loaded again and again through one pointer, and is another
   pointer in between: a smaller object. What was
   looked up for the first is not to be believed of the next. */
typedef struct { long *r; char *name; int n; } V;
static long two(V *v, int i, int j) { return v->r[i] + v->r[j]; }
static void change(V *v, long *to) { v->r = to; }
static long over(V *v, V *w, long *small, int i) {
	long s = v->r[i];
	w->r = small; /* v is w */
	return s + v->r[i];
}
int main(void) {
	long *big = calloc(64, sizeof(long)), *small = calloc(2, sizeof(long));
	V *v = calloc(1, sizeof *v); v->r = big; v->name = victim;
	V *w = launder(v);
	vn = 40;
	if (two(v, 1, vn) != 0) unsafe("a sum is wrong");
	change(w, small); change(w, big);
	big[vn] = 1;
	long x = over(v, w, small, vn);
	printf("%ld\n", x);
	unsafe("the second load was of the first one's object");
}
