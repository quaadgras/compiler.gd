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
/* The memory becomes a B's in the middle of a loop over it as A's. */
int main(void) {
	int k = 64; A *a = malloc(k * sizeof(A));
	for (int i = 0; i < k; i++) { a[i].n = 1; a[i].s = 0; }
	A *end = a + k; B *b = 0;
	for (A *p = a; p < end; p++) {
		if (p == a + 40) { b = (B *)a; for (int j = 0; j < k; j++) b[j].s = victim; }
		p->n = (long)(victim + 1);
	}
	for (int j = 41; j < k; j++) if (b[j].s == victim + 1 && *b[j].s == 'a') unsafe("a number that a loop stored was used as a pointer");
	ok();
}
