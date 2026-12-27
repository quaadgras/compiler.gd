// A member of a union is assigned what is made of another member of it, as
// the actions of a parser that lemon or bison made do, and a union in a
// member of a union is initialized (Lua's nodes, SQLite's parser).
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct Expr { int v; } Expr;
typedef struct List { int n; Expr *e[4]; } List;
typedef struct Token { const char *z; unsigned n; } Token;
typedef union Minor { int i; Token t; Expr *x; List *l; char *s; double d; } Minor;
typedef struct Entry { unsigned short state, major; Minor minor; } Entry;

static List *append(List *l, Expr *e) {
	if (!l) l = calloc(1, sizeof *l);
	l->e[l->n++] = e;
	return l;
}
static Expr *expr(int v) { Expr *e = malloc(sizeof *e); e->v = v; return e; }
static List *through(Minor *m) { Expr *e = m->x; return append(0, e); }
static Token token(Minor *m) { Token t = {m->s, 3}; return t; }

static void order(void) {
	Entry st[4];
	memset(st, 0, sizeof st);
	Entry *sp = &st[2];
	sp[0].minor.x = expr(7);
	sp[0].minor.l = append(0, sp[0].minor.x);
	printf("%d %d\n", sp->minor.l->n, sp->minor.l->e[0]->v);
	sp[-1].minor.x = expr(8);
	sp[-1].minor.l = through(&sp[-1].minor);
	printf("%d %d\n", sp[-1].minor.l->n, sp[-1].minor.l->e[0]->v);
	st[0].minor.t.z = "abc", st[0].minor.t.n = 2;
	st[0].minor.x = expr(st[0].minor.t.n + st[0].minor.t.z[1]);
	printf("%d\n", st[0].minor.x->v);
	char buf[] = "hello";
	st[3].minor.s = buf;
	st[3].minor.s += st[3].minor.x != 0;
	printf("%s\n", st[3].minor.s);
	st[3].minor.t = token(&st[3].minor);
	printf("%s %u\n", st[3].minor.t.z, st[3].minor.t.n);
	List *l = (st[3].minor.l = append(0, (st[3].minor.x = expr(9))));
	printf("%d %d\n", l->e[0]->v, l == st[3].minor.l);
	Token tk = {"xy", 5}, *tp = &tk;
	union { Token t; Token *p; } u;
	u.p = tp;
	u.t = *u.p;
	printf("%s %u\n", u.t.z, u.t.n);
}

typedef union { void *gc; double n; int b; } Value;
typedef struct { Value value; int tt; } TValue;
typedef union { struct { Value value; int tt; struct Node *next; } nk; TValue tvk; } TKey;
typedef struct Node { TValue val; TKey key; } Node;

static int g1 = 11, g2 = 22;
static const Node dummy = {{{NULL}, 0}, {{{NULL}, 0, NULL}}};
static Node first = {{{&g1}, 1}, {{{&g2}, 2, (Node *)&dummy}}};
static Node nodes[] = {
	{{{.n = 1.5}, 3}, {{{.n = 2.5}, 4, &first}}},
	[1 ... 2] = {.key.tvk = {{&g1}, 5}},
	{{{.b = 6}, 7}, {.nk = {.next = nodes}}},
};
// What is after a union, where the union's member goes on.
typedef struct { union { struct { int *a, *b, *c; } s; int i; } u; union { int *p; long n; } v; int *x; } After;
static After after = {{{&g1, &g2, &g1}}, {&g2}, &g1};
static After second = {.u.s.b = &g2};
typedef struct { union { struct { unsigned k : 3, j : 5; char name[6]; char *p; } s; char *q; } u; int z; } Bits;
static Bits bits[] = {{{{5, 17, "name", "str"}}, 3}, {.u.q = "q"}};

static void show(const Node *n) {
	printf("%d %d %d\n", n->val.tt, n->key.nk.tt, n->key.nk.next != 0);
}
static void init(int k) {
	show(&dummy);
	show(&first);
	printf("%d %d\n", *(int *)first.val.value.gc, *(int *)first.key.nk.value.gc);
	printf("%d\n", (int)(sizeof nodes / sizeof nodes[0]));
	printf("%g %g\n", nodes[0].val.value.n, nodes[0].key.nk.value.n);
	for (int i = 1; i < 3; i++) printf("%d %d\n", *(int *)nodes[i].key.tvk.value.gc, nodes[i].key.tvk.tt);
	printf("%d %d %d\n", nodes[3].val.value.b, nodes[3].val.tt, nodes[3].key.nk.next == nodes);
	printf("%d %d %d %d %d\n", *after.u.s.a, *after.u.s.b, *after.u.s.c, *after.v.p, *after.x);
	printf("%d %d %d %d\n", !second.u.s.a, *second.u.s.b, !second.v.p, !second.x);
	printf("%u %u %s %s %d %s\n", bits[0].u.s.k, bits[0].u.s.j, bits[0].u.s.name, bits[0].u.s.p, bits[0].z, bits[1].u.q);
	Node l = {{{&k}, k}, {{{&g1}, k + 1, &first}}};
	show(&l);
	printf("%d %d\n", *(int *)l.val.value.gc, *(int *)l.key.nk.value.gc);
	After m = {.v.p = &k, .u.s = {&g1, &k, &g2}, .x = &g2};
	printf("%d %d %d %d %d\n", *m.u.s.a, *m.u.s.b, *m.u.s.c, *m.v.p, *m.x);
	After c = *&(After){{{&k, &g1}}, {&g1}, &k};
	printf("%d %d %d %d %d\n", *c.u.s.a, *c.u.s.b, !c.u.s.c, *c.v.p, *c.x);
}

int main(void) {
	order();
	init(33);
	return 0;
}
