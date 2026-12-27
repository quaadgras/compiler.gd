#define C23_NO_ARENAS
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
typedef struct Slot { struct Slot *next; } Slot;
typedef struct { long n; char *name; } T;
static struct { Slot *free; char *start, *end; } pool;
static void init(int size, int n) {
	pool.start = malloc(size * n);
	Slot *p = (Slot *)pool.start;
	for (int i = 0; i < n; i++) { p->next = pool.free; pool.free = p; p = (Slot *)((char *)p + size); }
	pool.end = (char *)p;
}
static void *get(size_t n) { Slot *p; if ((p = pool.free) != 0) { pool.free = p->next; return p; } return malloc(n); }
static void put(void *v) {
	if ((char *)v >= pool.start && (char *)v < pool.end) { Slot *p = v; p->next = pool.free; pool.free = p; return; }
	free(v);
}
/* A slot is given back, and out again for the same type: the pointer to
   the first object is one to the second. */
int main(void) {
	init(sizeof(T), 8);
	T *old = get(sizeof(T)); old->n = 1; old->name = "old";
	T *kept = launder(old);
	put(old);
	T *new = get(sizeof(T)); new->n = 7; new->name = victim;
	kept->n = 99;
	if (new->n == 99) unsafe("an object was changed through a pointer to one that was given back");
	ok();
}
