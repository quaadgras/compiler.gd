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
   pointer in between: one that was freed. What was
   looked up for the first is not to be believed of the next. */
typedef struct { long *r; char *name; int n; } V;
static long freed(V *v, int i) {
	long s = v->r[i];
	free(v->r);
	long *o[8];
	for (int k = 0; k < 8; k++) { o[k] = malloc(64 * sizeof(long)); for (int n = 0; n < 64; n++) o[k][n] = 1000; }
	return s + v->r[i];
}
int main(void) {
	V *v = calloc(1, sizeof *v); v->r = calloc(64, sizeof(long)); v->name = victim;
	vn = 40;
	if (freed(v, vn) >= 1000) unsafe("what was freed was read as the next object");
	ok();
}
