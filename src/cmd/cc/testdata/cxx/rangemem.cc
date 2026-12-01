#include <cstdio>
#include <cstdlib>
#include <new>
// A range for over an array that is a member, whose next member is of
// another kind.
struct S {
	int *active[2];
	unsigned n[2];
	double d[2];
	int *last;
};
struct T { int v[2][3]; };
int main() {
	S *s = (S *)malloc(sizeof(S));
	int x[2] = {3, 4};
	int k = 0;
	for (int *&a : s->active)
		a = &x[k++];
	for (unsigned &n : s->n)
		n = k++;
	for (double &d : s->d)
		d = k++ / 2.0;
	s->last = &x[1];
	void *again = s;
	S *t = (S *)again;
	for (int *a : t->active)
		printf("%d ", *a);
	for (auto n : t->n)
		printf("%u ", n);
	for (const auto &d : t->d)
		printf("%g ", d);
	printf("%d\n", *t->last);
	T u{};
	for (auto &r : u.v)
		for (auto &e : r) {
			if (k == 100)
				continue;
			e = k++;
			if (k > 12)
				break;
		}
	for (auto &r : u.v)
		for (auto e : r)
			printf("%d ", e);
	int c = 0;
	for (char ch : "abc")
		c += ch;
	printf("%d\n", c);
	free(s);
}
