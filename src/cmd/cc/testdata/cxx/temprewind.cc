// A parse that is tried and dropped (the operand of ! is parsed first to
// look for an operator! of its class, and again as C's) drops the
// temporaries that it made: none of them is destroyed unconstructed
// (Godot's ERR_CONTINUE(!Dictionary(result[i]).has("asset")): Dictionary's
// destructor said its _p was null).
#include <stdio.h>
static int made, gone, bad;
struct V {
	int v;
	V(int x) : v(x) {}
	V(const char *) : v(1) {}
	V(const V &o) : v(o.v) {}
	~V() {}
};
struct D {
	int *p;
	D(const V &x) : p(new int(x.v)) { made++; }
	D(const D &o) : p(new int(*o.p)) { made++; }
	~D() { if (!p) { bad++; return; } gone++; delete p; p = nullptr; }
	bool has(const V &k) const { return *p % 2 == 0; }
	V get(const V &k) const { return V(*p); }
};
struct A {
	V items[6] = {V(0), V(1), V(2), V(3), V(4), V(5)};
	const V &operator[](int i) const { return items[i]; }
	int size() const { return 6; }
};
#define ERR_CONTINUE(m_cond) \
	if (m_cond) { \
		printf("skip\n"); \
		continue; \
	} else ((void)0)
int main() {
	A result;
	int sum = 0;
	for (int i = 0; i < result.size(); i++) {
		ERR_CONTINUE(!D(result[i]).has("asset"));
		D r = D(result[i]).get("asset");
		sum += *r.p;
	}
	printf("sum %d made %d gone %d bad %d\n", sum, made, gone, bad);
	return 0;
}
