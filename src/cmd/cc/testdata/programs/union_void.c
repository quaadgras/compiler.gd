// A union that is reached through a void *, and memory that is a union no more.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
typedef union { long i; char *s; } A;      // a number or a pointer
typedef union { char *s; int *n; } B;      // pointers only
struct pair { char *a, *b; };
typedef union { int k; struct pair p; } C; // a value of more than its bytes
static void *id(void *volatile p) { return p; }
int main(void) {
	A *a = malloc(sizeof *a); B *b = malloc(sizeof *b); C *c = malloc(sizeof *c);
	a->s = "one"; printf("%s\n", *(char **)id(a));
	*(char **)id(a) = "two"; printf("%s\n", a->s);
	b->s = "three"; printf("%s\n", *(char **)id(b));
	*(char **)id(b) = "four"; printf("%s\n", b->s);
	c->p.a = "five", c->p.b = "six";
	struct pair *q = id(c); printf("%s %s\n", q->a, q->b);
	q->b = "seven"; printf("%s\n", c->p.b);
	void *m = malloc(16 * 8);
	for (int i = 0; i < 8; i++) ((A *)m)[i].s = i & 1 ? "x" : "y";
	char **v = m;
	for (int i = 0; i < 8; i++) v[i] = i & 1 ? "odd" : "even";
	for (int i = 0; i < 8; i++) printf("%s ", v[i]);
	puts("");
	return 0;
}
