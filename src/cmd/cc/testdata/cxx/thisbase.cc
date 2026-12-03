// A member function's use of its base (the class's first member) and of
// what a base has, through this, and loads of atomics that are const:
// neither is a conversion of a pointer that is checked as it runs.
#include <atomic>
#include <cstdio>
#include <vector>

struct B {
	int x;
	int getx() const { return x; }
};
struct M {
	int m;
};
struct D : B, M {
	int y;
	int sum() const { return getx() + m + y; }
	const B *base() const { return this; }
	const M *second() const { return this; }
};
struct S {
	std::atomic<unsigned> n{3};
	std::atomic<S *> p{nullptr};
	unsigned get() const { return n.load(); }
};
struct Shape {
	std::vector<std::vector<int>> rows;
	int total() const {
		int t = 0;
		for (const std::vector<int> *r = rows.data(), *e = rows.data() + rows.size(); r != e; ++r)
			for (const int *i = r->data(), *ie = r->data() + r->size(); i != ie; ++i)
				t += *i;
		return t;
	}
};

int main() {
	D d;
	d.x = 1;
	d.m = 10;
	d.y = 100;
	printf("%d %d %d\n", d.sum(), d.base()->x, d.second()->m);
	S s;
	s.p.store(&s);
	const S &c = s;
	printf("%u %d\n", c.get(), c.p.load() == &s);
	Shape sh;
	for (int i = 0; i < 50; i++) {
		sh.rows.emplace_back();
		for (int j = 0; j <= i; j++)
			sh.rows.back().push_back(i * j);
	}
	printf("%d %zu\n", sh.total(), sh.rows.size());
}
