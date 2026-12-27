// A union of objects that begin alike, which is only pointed to, one that
// there is an object of as well, and closures without their last array.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef union Obj Obj;
#define HEAD Obj *next; unsigned char tt, marked
typedef struct { HEAD; } Head;
typedef union { double d; void *p; long l; } Align;
typedef union Str { Align dummy; struct { HEAD; unsigned hash; size_t len; } s; } Str;
typedef struct { HEAD; int n; Obj **items; } Table;
typedef struct { HEAD; unsigned char isC, n; int (*f)(int); long up[1]; } CClosure;
typedef struct { HEAD; unsigned char isC, n; const char *proto; Obj *up[1]; } LClosure;
typedef union Closure { CClosure c; LClosure l; } Closure;
union Obj { Head h; Str str; Table t; Closure cl; };

typedef union Ev { struct { union Ev *next; int kind; } any; struct { union Ev *next; int kind; char *text; } key; } Ev;

static Obj *all;
static void link_obj(Obj *o, int tt) { o->h.next = all; o->h.tt = tt; o->h.marked = 0; all = o; }
static Str *newstr(const char *s) {
	size_t n = strlen(s);
	Str *t = malloc(sizeof(Str) + n + 1);
	t->s.len = n; t->s.hash = (unsigned)n * 31;
	memcpy(t + 1, s, n + 1);
	link_obj((Obj *)t, 1);
	return t;
}
static int twice(int x) { return 2 * x; }

int main(void) {
	Str *a = newstr("alpha"), *b = newstr("be");
	Table *t = malloc(sizeof *t);
	t->n = 2; t->items = malloc(2 * sizeof *t->items);
	t->items[0] = (Obj *)a; t->items[1] = (Obj *)b;
	link_obj((Obj *)t, 2);
	Closure *c = malloc(sizeof(CClosure) - sizeof(long)), *l = malloc(sizeof(LClosure) + sizeof(Obj *));
	link_obj((Obj *)c, 3); link_obj((Obj *)l, 3);
	c->c.isC = 1; c->c.n = 0; c->c.f = twice;
	l->l.isC = 0; l->l.n = 2; l->l.proto = "proto"; l->l.up[0] = (Obj *)a; l->l.up[1] = (Obj *)t;
	for (int k = 0; k < 3; k++)
		for (Obj *o = all; o; o = o->h.next) {
			o->h.marked++;
			switch (o->h.tt) {
			case 1: printf("str %s %zu %u\n", (char *)(&o->str + 1), o->str.s.len, o->str.s.hash); break;
			case 2: printf("table %d %s\n", o->t.n, (char *)((Str *)o->t.items[o->t.n - 1] + 1)); break;
			case 3:
				if (o->cl.c.isC) printf("C %d\n", o->cl.c.f(21));
				else printf("Lua %s %d %s\n", o->cl.l.proto, o->cl.l.up[1]->h.tt, (char *)(&o->cl.l.up[0]->str + 1));
			}
		}
	printf("%zu %d\n", sizeof(Obj) >= sizeof(CClosure), all->h.marked);

	Ev e = { .key = { 0, 7, "a key" } }, f = e, q[2];
	f.any.kind++; q[0] = e; q[1] = f; q[0].any.next = &q[1];
	for (Ev *p = q; p; p = p->any.next) printf("%d %s\n", p->any.kind, p->key.text);
	return 0;
}
