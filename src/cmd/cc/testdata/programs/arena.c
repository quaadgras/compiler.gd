// Allocators of the program's own, in a file that asks to do without its
// arenas: those that go on without (cmd/cc's arena.go gives them none), and
// those that would not, which are left as they are.
#define C23_NO_ARENAS
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct Slot { struct Slot *next; } Slot;
typedef struct { int n; char *name; } A;
typedef struct { char *name; double d; } B;

// Slots, and malloc if there is none.
static struct { Slot *free; char *start, *end; int slots; } pool;
static void pool_init(int size, int n) {
	pool.start = malloc(size * n);
	Slot *p = (Slot *)pool.start;
	for (int i = 0; i < n; i++) { p->next = pool.free; pool.free = p; p = (Slot *)&((char *)p)[size]; }
	pool.end = (char *)p; pool.slots = n;
}
static void *pool_get(size_t n) {
	Slot *p;
	if ((p = pool.free) != 0) { pool.free = p->next; return p; }
	return malloc(n);
}
static void pool_put(void *v) {
	if ((char *)v >= pool.start && (char *)v < pool.end) { Slot *p = v; p->next = pool.free; pool.free = p; return; }
	free(v);
}

// Slots, and nothing if there is none: a program that counts on that.
static struct { Slot *free; } fixed;
static void fixed_init(int size, int n) {
	Slot *p = malloc(size * n);
	for (int i = 0; i < n; i++) { p->next = fixed.free; fixed.free = p; p = (Slot *)((char *)p + size); }
}
static void *fixed_get(void) {
	Slot *p = fixed.free;
	if (p) { fixed.free = p->next; return p; }
	return 0;
}

// Slots, and more of them if there is none.
static struct { Slot *free; int chunks; } more;
static void more_fill(int size, int n) {
	Slot *p = malloc(size * n);
	more.chunks++;
	for (int i = 0; i < n; i++) { p->next = more.free; more.free = p; p = (Slot *)((char *)p + size); }
}
static void *more_get(int size) {
	if (!more.free) more_fill(size, 8);
	Slot *p = more.free;
	more.free = p->next;
	return p;
}

// A list of what is in an array, which is no allocator.
typedef struct Item { struct Item *next; int v; } Item;
static struct { Item *first; } items;
static int items_sum(void) { int s = 0; for (Item *p = items.first; p; p = p->next) s += p->v; return s; }
static Item *items_take(void) {
	Item *p;
	if ((p = items.first) != 0) { items.first = p->next; return p; }
	return 0;
}

// One after another in a block that grows, or each by itself.
typedef struct Rec { union { struct Rec *next; int off; } u; int n; } Rec;
typedef struct { char *mem; int used, size; Rec *last; } Log;
static int log_init(Log *l) {
	memset(l, 0, sizeof *l);
	l->size = 64;
	l->mem = malloc(l->size);
	if (!l->mem) return 1;
	return 0;
}
static void log_add(Log *l, int n) {
	Rec *r;
	if (l->mem) {
		if (l->used + (int)sizeof(Rec) > l->size) {
			int off = l->last ? (int)((char *)l->last - l->mem) : -1;
			char *m = realloc(l->mem, l->size *= 2);
			if (off >= 0) l->last = (Rec *)&m[off];
			l->mem = m;
		}
		r = (Rec *)&l->mem[l->used];
		l->used += sizeof(Rec);
		r->u.off = l->last ? (int)((char *)l->last - l->mem) : -1;
	} else {
		r = malloc(sizeof(Rec));
		r->u.next = l->last;
	}
	r->n = n;
	l->last = r;
}
static int log_sum(Log *l) {
	int s = 0;
	for (Rec *r = l->last; r;) {
		s = s * 3 + r->n;
		if (l->mem) r = r->u.off < 0 ? 0 : (Rec *)&l->mem[r->u.off];
		else r = r->u.next;
	}
	return s;
}

int main(void) {
	pool_init(48, 16);
	void *v[40];
	for (int round = 0; round < 3; round++) {
		for (int i = 0; i < 40; i++) {
			if ((i + round) % 2) { A *a = v[i] = pool_get(48); a->n = i; a->name = "a"; }
			else { B *b = v[i] = pool_get(48); b->name = "b"; b->d = i; }
		}
		double s = 0;
		for (int i = 0; i < 40; i++) s += (i + round) % 2 ? ((A *)v[i])->n + ((A *)v[i])->name[0] : ((B *)v[i])->d * 2 + ((B *)v[i])->name[0];
		printf("pool %g\n", s);
		for (int i = 0; i < 40; i++) pool_put(v[i]);
	}
	fixed_init(32, 5);
	int n = 0;
	while (fixed_get()) n++;
	printf("fixed %d\n", n);
	for (int i = 0; i < 20; i++) ((A *)more_get(32))->n = i;
	printf("more %d\n", more.chunks);
	enum { N = 10 };
	Item *it = calloc(N, sizeof *it);
	int m = N;
	for (int i = 0; i < m; i++) { it->next = items.first; items.first = it; it = (Item *)((char *)it + sizeof *it); }
	for (Item *p = items.first; p; p = p->next) p->v = ++n;
	printf("items %d", items_sum());
	items_take();
	printf(" %d\n", items_sum());
	Log l;
	if (log_init(&l)) return 1;
	for (int i = 0; i < 30; i++) log_add(&l, i % 4);
	printf("log %d\n", log_sum(&l));
	return 0;
}
