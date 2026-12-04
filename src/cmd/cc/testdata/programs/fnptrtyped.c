// Calls through pointers to functions whose parameters point to
// types: by a pointer of the function's own type, and by one of
// another type that the pointer was cast to.
#include <stdio.h>
struct V { long type; long v; };
typedef void (*Op)(const struct V *, const struct V *, struct V *);
typedef struct V *(*Pick)(struct V *, struct V *);
static void add(const struct V *a, const struct V *b, struct V *r) { r->v = a->v + b->v; }
static void mul(const struct V *a, const struct V *b, struct V *r) { r->v = a->v * b->v; }
static void sub(void *a, void *b, void *r) { ((struct V *)r)->v = ((struct V *)a)->v - ((struct V *)b)->v; }
static struct V *larger(struct V *a, struct V *b) { return a->v > b->v ? a : b; }
static void *first(void *a, void *b) { return a; }
Op ops[3];
Pick picks[2];
int main(void) {
	ops[0] = add; ops[1] = mul; ops[2] = (Op)sub;
	picks[0] = larger; picks[1] = (Pick)first;
	struct V a = {0, 3}, b = {0, 5}, r = {0, 0};
	long s = 0;
	for (long i = 0; i < 1000; i++) {
		a.v = i;
		ops[i % 3](&a, &b, &r);
		s += r.v + picks[i & 1](&a, &b)->v;
	}
	printf("%ld\n", s);
	void (*g)(void *, void *, void *) = (void (*)(void *, void *, void *))add;
	g(&a, &b, &r);
	void *(*h)(void *, void *) = (void *(*)(void *, void *))larger;
	printf("%ld %ld\n", r.v, ((struct V *)h(&a, &b))->v);
	return 0;
}
