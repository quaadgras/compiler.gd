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
/* One thread stores an integer, the address of what it was not given, in
 * a loop whose checks were made before it; another claims the words for
 * pointers meanwhile, and loads through what it finds there. */
enum { N = 512 };
static long *a;
static volatile int go;
static void fill(long *a, int n, long v) { for (int i = 0; i < n; i++) a[i] = v; }
static void *writer(void *arg) {
	long v = (long)(uintptr_t)arg;
	fill(a, N, v);
	go = 1;
	for (;;) fill(a, N, v);
}
int main(void) {
	pthread_t t;
	long *secret = malloc(sizeof *secret), *mine = malloc(sizeof *mine);
	*secret = 0x5ec4e7; *mine = 1;
	a = malloc(N * sizeof *a);
	pthread_create(&t, 0, writer, secret);
	while (!go) ;
	long **p = launder(a);
	for (int i = 0; i < N; i++) p[i] = mine;
	for (int r = 0; r < 300; r++)
		for (int i = 0; i < N; i++) {
			long *q = p[i];
			if (q != mine && q && *q == 0x5ec4e7) unsafe("an integer that a loop stored was used as a pointer");
		}
	ok();
}
