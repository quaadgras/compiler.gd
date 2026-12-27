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
/* A pointer that steps past its array's end, and is used there. */
int main(void) {
	A *a = malloc(16 * sizeof(A)); long *after = malloc(16 * sizeof(A));
	for (int i = 0; i < 32; i++) after[i] = 1;
	vn = 40; A *p = a;
	for (int i = 0; i < vn; i++, p++) p->n = 7;
	unsafe("a loop went past its array");
}
