// As aggmember.cc, with braces for the member: list-initialization by a
// constructor (Godot's Vector<String> of { "a", "b" }), and by an
// initializer_list's.
#include <stdio.h>
#include <initializer_list>
struct P {
	int a, b;
	P(int x, int y) : a(x + 1), b(y + 1) { printf("P %d %d\n", x, y); }
};
struct L {
	int n = 0, sum = 0;
	L(std::initializer_list<int> l) {
		for (int v : l) n++, sum += v;
	}
};
struct R { P p; L l; int n; };
static R rs[] = {
	{ { 1, 2 }, { 1, 2, 3 }, 3 },
	{ { 4, 5 }, {}, 6 },
};
int main() {
	R local[] = { { { 7, 8 }, { 9 }, 9 } };
	for (auto &r : rs)
		printf("%d %d %d %d %d\n", r.p.a, r.p.b, r.l.n, r.l.sum, r.n);
	printf("%d %d %d %d %d\n", local[0].p.a, local[0].p.b, local[0].l.n, local[0].l.sum, local[0].n);
}
