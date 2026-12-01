#include <cstdio>
#include <cstdlib>
// A struct whose last member is an array of none, of pointers: its other
// members are what they are.
struct App { const void *obj; int (*f)(const void *); unsigned long mask; };
struct Acc { unsigned long digest[3]; unsigned count = 0; unsigned user = -1; App subs[0]; };
struct Odd { unsigned n; const char *names[]; };
struct Bytes { int n; char b[0]; };
static int get(const void *p) { return *(const int *)p; }
int main() {
	int x[3] = {4, 5, 6};
	Acc *a = (Acc *)calloc(1, sizeof(Acc) + 3 * sizeof(App));
	a->user = 7;
	for (int i = 0; i < 3; i++) {
		App *e = &a->subs[a->count++];
		e->obj = &x[i]; e->f = get; e->mask = 1ul << i;
	}
	for (auto &d : a->digest) d = ~0ul;
	int s = 0;
	for (unsigned k = 0; k < a->count; k++) s = s * 10 + a->subs[k].f(a->subs[k].obj) + a->subs[k].mask;
	Odd *o = (Odd *)malloc(sizeof(Odd) + 2 * sizeof(char *));
	o->n = 2; o->names[0] = "p"; o->names[1] = "q";
	Bytes *b = (Bytes *)malloc(sizeof(Bytes) + 4);
	b->n = 3;
	for (int i = 0; i < 4; i++) b->b[i] = "xyz"[i];
	Acc local{};
	Acc copy = *a;
	printf("%d %u %u %s%s %s %d %d %u %u\n", s, a->count, a->user, o->names[0], o->names[1], b->b, (int)sizeof(Acc), (int)sizeof(Odd), local.user, copy.count);
}
