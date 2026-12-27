// Pointers in memory that the program looks at as integers, and as pointers
// again: each is the one that was stored, and where it was copied to
// meanwhile (runtime/cclaim.go's cCopied).
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct { int *p, *n; } P;
typedef struct { long v[1000]; } L; // 500 of them
typedef struct { P v[500]; } Q;
enum { M = 2, N = M * 500 };

static long as_longs(P *p) {
	long s = 0;
	for (int i = 0; i < M; i++) { L *l = (L *)&p[i * 500]; s += (l->v[1] != 0) + (l->v[999] != 0); l->v[1] ^= 0; }
	return s;
}
static long as_pointers(P *p) {
	long s = 0;
	for (int i = 0; i < M; i++) {
		Q *q = (Q *)&p[i * 500];
		for (int j = 0; j < 500; j++) s += q->v[j].p ? *q->v[j].p * (j % 7 + 1) + *q->v[j].n : 1000000;
	}
	return s;
}

int main(void) {
	static int v[100];
	int *h = malloc(100 * sizeof(int));
	for (int i = 0; i < 100; i++) { v[i] = i; h[i] = 100 + i; }
	P *p = malloc(N * sizeof(P));
	for (int i = 0; i < N; i++) { p[i].p = i % 2 ? &v[i % 100] : &h[i % 100]; p[i].n = &h[i / 7 % 100]; }
	printf("%ld\n", as_pointers(p));
	for (int k = 0; k < 2; k++) {
		printf("%ld", as_longs(p));
		printf(" %ld\n", as_pointers(p));
	}
	// They are moved while they are integers.
	printf("%ld", as_longs(p));
	p = realloc(p, 2 * N * sizeof(P));
	printf(" %ld\n", as_pointers(p));
	printf("%ld", as_longs(p));
	P *q = malloc(N * sizeof(P));
	memcpy(q, p, N * sizeof(P));
	free(p);
	printf(" %ld\n", as_pointers(q));
	// And within the block.
	printf("%ld", as_longs(q));
	memmove(q, q + 1, (N - 1) * sizeof(P));
	printf(" %ld\n", as_pointers(q));
	return 0;
}
