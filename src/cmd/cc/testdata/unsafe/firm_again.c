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
typedef struct { char *name; long n; } T;
typedef struct { long n; char *name; } U;
/* A pointer that was made when the memory was another type's, used again
   and again while the memory goes from one to the other. */
int main(void) {
	T *t = malloc(8 * sizeof(T));
	for (int i = 0; i < 8; i++) { t[i].name = victim; t[i].n = i; }
	U *u = (U *)t, *p = u; p += 3;
	for (int i = 0; i < 50; i++) {
		p->n = (long)(victim + 1);
		T *w = t + 3;
		if (w->name == victim + 1 && *w->name == 'a') unsafe("a number was used as a pointer");
		w->name = victim;
		if (p->n == (long)victim) p->n++;
		if (w->name == victim + 1 && *w->name == 'a') unsafe("a pointer was changed as a number");
	}
	ok();
}
