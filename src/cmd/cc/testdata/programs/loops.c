/* Loops whose checks are made once before them: what gcc's print, these
 * do (cmd/compile/internal/ssa/cloops.go). */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

struct point { double x, y; int id; };
struct name { const char *s; int len; };
struct list { int n; int *a; struct name *names; struct list *next; };

static long range(int *a, int n) { long s = 0; for (int *p = a; p < a + n; p++) s += *p; return s; }
static long down(int *a, int n) { long s = 0; for (int *p = a + n; p-- > a;) s = s * 3 + *p; return s; }
static int length(const char *s) { const char *p = s; while (*p) p++; return p - s; }
static void copy(char *d, const char *s) { while ((*d++ = *s++)) ; }
static void add(double *c, const double *a, const double *b, int n) { for (int i = 0; i < n; i++) c[i] = a[i] + b[i]; }
static double column(double *m, int w, int h, int c) { double s = 0; for (int i = 0; i < h; i++) s += m[i * w + c]; return s; }
static int find(int *a, int n, int x) { for (int i = 0; i < n; i++) if (a[i] == x) return i; return -1; }
static long held(struct list *l) { long s = 0; for (int i = 0; i < l->n; i++) s += l->a[i] + l->names[i].len + (l->names[i].s != 0); return s; }
static void move(struct point *p, struct point *e) { for (; p != e; p++) { p->x += p->y; p->id++; } }
static long wrap(unsigned char *a, unsigned char k, int n) { long s = 0; for (int i = 0; i < n; i++) s = s * 7 + a[k++]; return s; }
static long until(int *a, int n) { long s = 0; for (int i = 0;; i++) { if (i == n) break; s += a[i]; } return s; }
static void overlap(int *a, int n) { for (int i = 1; i < n; i++) a[i] += a[i - 1]; }
static long grow(int n) {
	/* The array is made anew in the loop. */
	int cap = 4; long s = 0;
	int *a = malloc(cap * sizeof *a);
	for (int i = 0; i < n; i++) {
		if (i == cap) { cap *= 2; a = realloc(a, cap * sizeof *a); }
		a[i] = i * i;
	}
	for (int i = 0; i < n; i++) s += a[i];
	free(a);
	return s;
}
static long deep(int n) { char pad[4000]; memset(pad, n, sizeof pad); return n ? pad[n] + deep(n - 1) : 0; }
static long onstack(void) {
	/* The stack moves in the loop, and between two. */
	int a[100]; long s = 0;
	for (int i = 0; i < 100; i++) a[i] = i;
	for (int i = 0; i < 100; i++) { if (i == 50) s += deep(60); s += a[i]; }
	int *p = a;
	for (int i = 0; i < 100; i++) s += p[i];
	return s;
}
/* The words are used for something else between two loops, and in one. */
static long reuse(void) {
	long **p = calloc(64, sizeof *p), *a = (long *)p, x = 5, s = 0;
	for (int i = 0; i < 64; i++) a[i] = i;
	for (int i = 0; i < 64; i++) s += a[i];
	for (int i = 0; i < 64; i++) p[i] = &x;
	for (int i = 0; i < 64; i++) s += *p[i];
	return s;
}
static long matrix(int n) {
	long *a = calloc(n * n, 8), *b = calloc(n * n, 8), *c = calloc(n * n, 8), s = 0;
	for (int i = 0; i < n * n; i++) { a[i] = i % 7; b[i] = i % 5; }
	for (int i = 0; i < n; i++) for (int k = 0; k < n; k++) for (int j = 0; j < n; j++) c[i * n + j] += a[i * n + k] * b[k * n + j];
	for (int i = 0; i < n * n; i++) s = s * 31 + c[i];
	return s;
}

int main(void) {
	static const int sizes[] = {0, 1, 2, 7, 8, 9, 63, 64, 65, 127, 128, 129, 300};
	for (unsigned k = 0; k < sizeof sizes / sizeof *sizes; k++) {
		int n = sizes[k];
		/* Each is as large as what is in it: the last step is to its end. */
		int *a = malloc((n ? n : 1) * sizeof *a);
		for (int i = 0; i < n; i++) a[i] = i * 3 + 1;
		char *s = malloc(n + 1), *d = malloc(n + 1);
		memset(s, 'x', n); s[n] = 0;
		copy(d, s);
		double *x = calloc(n + 1, 8), *y = calloc(n + 1, 8), *z = calloc(n + 1, 8);
		for (int i = 0; i < n; i++) { x[i] = i; y[i] = i / 2.0; }
		add(z, x, y, n); add(x, x, z, n);
		struct point *p = calloc(n + 1, sizeof *p);
		for (int i = 0; i < n; i++) p[i].y = i;
		move(p, p + n);
		struct list l = {n, a, calloc(n + 1, sizeof(struct name)), 0};
		for (int i = 0; i < n; i++) { l.names[i].len = i; l.names[i].s = i % 3 ? s : 0; }
		printf("%d: %ld %ld %d %d %g %g %d %d %ld %g %ld", n, range(a, n), down(a, n), length(d), strcmp(s, d), z[n / 2], x[n / 2], find(a, n, 3 * n - 2), find(a, n, -1), held(&l), p[n / 2].x, until(a, n));
		overlap(a, n);
		printf(" %d %ld\n", n ? a[n - 1] : 0, grow(n));
	}
	unsigned char *b = malloc(256);
	for (int i = 0; i < 256; i++) b[i] = i ^ 0x5a;
	double *m = calloc(30 * 20, 8);
	for (int i = 0; i < 600; i++) m[i] = i;
	printf("%ld %g %g %ld %ld %ld\n", wrap(b, 200, 300), column(m, 20, 30, 0), column(m, 20, 30, 19), onstack(), reuse(), matrix(17));
	return 0;
}
