// What an allocator of a program's own does with pointers: it keeps a
// block's size before the block and moves it with realloc, gives a block
// again for something else, and saves a struct's bytes in an array.
#include <stddef.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef long long i64;

static void *mem_malloc(int n) {
	i64 *p = malloc(n + 8);
	p[0] = n;
	return p + 1;
}
static void *mem_realloc(void *prior, int n) {
	i64 *p = (i64 *)prior;
	p--;
	p = realloc(p, n + 8);
	p[0] = n;
	return p + 1;
}
static int mem_size(void *p) { return (int)((i64 *)p)[-1]; }
static void mem_free(void *p) { free((i64 *)p - 1); }

typedef struct Column { char *name; int type; short hash; } Column;

static void columns(void) {
	Column *c = 0;
	static const char *names[] = {"type", "name", "tbl_name", "rootpage", "sql"};
	for (int i = 0; i < 5; i++) {
		c = c ? mem_realloc(c, (i + 1) * sizeof *c) : mem_malloc(sizeof *c);
		char *z = mem_malloc(strlen(names[i]) + 1);
		strcpy(z, names[i]);
		c[i].name = z, c[i].type = i, c[i].hash = i * 7;
	}
	for (int i = 0; i < 5; i++) printf("%s %d %d\n", c[i].name, c[i].type, c[i].hash);
	printf("%d\n", mem_size(c));
	for (int i = 0; i < 5; i++) mem_free(c[i].name);
	mem_free(c);
}

// Slots of one block, each used for one type and then another.
typedef struct Slot { struct Slot *next; } Slot;
typedef struct Expr { union { int i; char *z; } u; struct Expr *left; union { void *p; struct Expr *e; } x; } Expr;
static Slot *freelist;
static void *slot(void) { Slot *s = freelist; freelist = s->next; return s; }
static void release(void *p) { Slot *s = p; s->next = freelist; freelist = s; }

static void reuse(void) {
	char *pool = malloc(8 * 128);
	for (int i = 0; i < 8; i++) release(pool + i * 128);
	for (int round = 0; round < 3; round++) {
		Expr *e = slot(), *l = slot();
		memset(e, 0, sizeof *e), memset(l, 0, sizeof *l);
		l->u.z = "leaf", e->left = l, e->x.e = l;
		printf("%s %s\n", e->left->u.z, e->x.e->u.z);
		Column *c = slot();
		c->name = "a column", c->type = round;
		release(e);
		void *n = slot(); // which was the Expr's
		memcpy(n, c, sizeof *c);
		Column *d = n;
		printf("%s %d %s\n", d->name, d->type, l->u.z);
		release(d), release(c), release(l);
	}
	free(pool);
}

typedef struct Parse { int depth; char *err; Column *col; const char *tail; int n; struct Parse *outer; } Parse;
#define TAIL(p) (((char *)(p)) + offsetof(Parse, err))
#define TAIL_SIZE (sizeof(Parse) - offsetof(Parse, err))

static int run(Parse *p) {
	Column inner = {"inner", 1, 2};
	p->col = &inner, p->err = "none", p->tail = "x", p->n++;
	return printf("%s %s %d\n", p->col->name, p->err, p->n);
}
static void nested(Parse *p) {
	char save[TAIL_SIZE];
	p->depth++;
	memcpy(save, TAIL(p), TAIL_SIZE);
	memset(TAIL(p), 0, TAIL_SIZE);
	run(p);
	memcpy(TAIL(p), save, TAIL_SIZE);
	p->depth--;
}

int main(void) {
	columns();
	reuse();
	Column c = {"outer", 5, 6};
	Parse p = {0, "err", &c, "tail", 40, &p};
	nested(&p);
	printf("%d %s %s %s %d %d\n", p.depth, p.err, p.col->name, p.tail, p.n, p.outer == &p);
	return 0;
}
