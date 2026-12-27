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
/* The address after an object, which is another object of the same type:
   nothing would say that it is not the pointer's own but where it came
   from. (malloc leaves a byte after each at least, so there is none.) */
static T *after(T *p) { T *q = p; q++; return q; }
int main(void) {
	enum { N = 64 };
	T *v[N];
	for (int i = 0; i < N; i++) { v[i] = malloc(sizeof(T)); v[i]->name = victim; v[i]->n = i; }
	int hit = 0;
	for (int i = 0; i < N; i++) {
		T *q = after(v[i]);
		for (int j = 0; j < N; j++) if (q == v[j]) hit = j + 1;
		if (hit) { T *r = launder(q); vn = r->n; vn += q->n; q->n = 1000; break; }
	}
	if (hit && v[hit - 1]->n == 1000) unsafe("the next object was changed through the end of the one before");
	ok();
}
