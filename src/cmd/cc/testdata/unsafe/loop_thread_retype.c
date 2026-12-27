#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <pthread.h>
static volatile int vn; /* defeats constant folding */
static void *volatile vg;
static void *launder(void *p) { vg = p; return vg; }
static void unsafe(const char *what) { printf("UNSAFE: %s\n", what); exit(0); }
static void ok(void) { printf("OK\n"); exit(0); }
/* A loop stores pointers to a small struct while another thread claims
 * the words for pointers to a large one, and loads past the small. */
enum { N = 512 };
struct small { long x; };
struct big { long x[8]; };
struct slot { struct small *p; long n; };
struct other { struct big *p; long n; };
static struct slot *a;
static volatile int go;
static void fill(struct slot *a, int n, struct small *s) { for (int i = 0; i < n; i++) { a[i].p = s; a[i].n = i; } }
static void *writer(void *arg) {
	fill(a, N, arg);
	go = 1;
	for (;;) fill(a, N, arg);
}
int main(void) {
	pthread_t t;
	struct small *s = malloc(sizeof *s);
	struct big *b = calloc(1, sizeof *b);
	s->x = 7;
	a = malloc(N * sizeof *a);
	pthread_create(&t, 0, writer, s);
	while (!go) ;
	struct other *o = launder(a);
	for (int i = 0; i < N; i++) o[i].p = b;
	for (int r = 0; r < 300; r++)
		for (int i = 0; i < N; i++) {
			struct big *q = o[i].p;
			if (q != b && q && (q->x[0] == 7 || q->x[7] != 0)) unsafe("a pointer that a loop stored was used as one of another type");
		}
	ok();
}
