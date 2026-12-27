// Programs with an arena that say something else without it, all of them
// correct: a file that does not ask for it (C23_NO_ARENAS, cmd/cc's arena.go)
// has the arenas that it makes.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct S { struct S *next; int v; } S;
typedef struct { S *free; char *start, *end; } Pool;

#define FILL(a, n) \
	S *p = (S *)(a).start; \
	for (int i = 0; i < (n); i++) { p->next = (a).free; (a).free = p; p = (S *)((char *)p + sizeof(S)); } \
	(a).end = (char *)p;

// It walks over its block.
static Pool walk;
static S *walk_get(void) { S *p; if ((p = walk.free) != 0) { walk.free = p->next; return p; } return malloc(sizeof(S)); }
static int walk_sum(void) {
	int n = 8, t = 0;
	walk.start = calloc(n, sizeof(S));
	FILL(walk, n)
	for (int i = 0; i < 8; i++) walk_get()->v = i;
	for (S *s = (S *)walk.start; (char *)s < walk.end; s++) t += s->v;
	return t;
}

// It counts to the number of its slots.
static Pool count;
static S *count_get(void) { S *p; if ((p = count.free) != 0) { count.free = p->next; return p; } return malloc(sizeof(S)); }
static int count_sum(void) {
	int n = 8, t = 0;
	count.start = calloc(n, sizeof(S));
	FILL(count, n)
	for (int i = 0; i < n; i++) { S *s = count_get(); s->v = i; t += s->v; }
	return t;
}

// It looks whether it has a pool.
static Pool made;
static S *made_get(void) { S *p; if ((p = made.free) != 0) { made.free = p->next; return p; } return malloc(sizeof(S)); }
static int made_init(int n) {
	made.start = calloc(n, sizeof(S));
	FILL(made, n)
	return made.free != 0;
}

// It allocates, where the pool is empty, what it says that in.
static Pool msg;
static S *msg_get(void) {
	S *p;
	if ((p = msg.free) != 0) { msg.free = p->next; return p; }
	char *m = malloc(32);
	snprintf(m, 32, "empty");
	puts(m);
	free(m);
	return 0;
}

// A block of its own, or none for a failure.
typedef struct { char *mem; int used, size; } Buf;
static int buf_init(Buf *b) { b->used = 0; b->size = 256; b->mem = malloc(b->size); return b->mem != 0; }
static S *buf_get(Buf *b) {
	S *r;
	if (b->mem) { r = (S *)&b->mem[b->used]; b->used += sizeof(S); }
	else r = malloc(sizeof(S));
	r->next = 0;
	return r;
}

int main(void) {
	printf("walk %d\n", walk_sum());
	printf("count %d\n", count_sum());
	if (made_init(8)) { S *s = made_get(); s->v = 28; printf("made %d\n", s->v); } else puts("no pool");
	int n = 8;
	msg.start = calloc(n, sizeof(S));
	FILL(msg, n)
	S *s = msg_get();
	if (s) { s->v = 28; printf("msg %d\n", s->v); }
	Buf b;
	if (!buf_init(&b)) { puts("no buffer"); return 0; }
	for (int i = 0; i < 8; i++) buf_get(&b)->v = i;
	int t = 0;
	for (S *q = (S *)b.mem; (char *)q < b.mem + b.used; q++) t += q->v;
	printf("buf %d used %d\n", t, b.used);
	return 0;
}
