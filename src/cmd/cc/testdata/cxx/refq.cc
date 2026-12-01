#include <cstdio>
#include <utility>
struct It {
	int v = 0;
	It &operator+=(int n) & { v += n; return *this; }
	It operator+=(int n) && { v += n * 10; return *this; }
	It &operator++() & { v++; return *this; }
	It operator++() && { v += 100; return *this; }
	template <class T> It &operator>>(T &o) & { o = v; v++; return *this; }
	template <class T> It operator>>(T &o) && { o = v + 1000; return *this; }
	const char *who() const & { return "const&"; }
	const char *who() && { return "&&"; }
	const char *who() & { return "&"; }
	const char *only() && { return "only&&"; }
	operator int() && { return 7; }
	operator int() const & { return 8; }
	It make() { return *this; }
};
int main() {
	It a;
	const It c{};
	a += 2;
	It b = It() += 3;
	printf("%d %d\n", a.v, b.v);
	++a;
	printf("%d %d\n", a.v, (++It()).v);
	int x, y;
	a >> x;
	It() >> y;
	printf("%d %d %s %s %s %s %s %s\n", x, y, a.who(), c.who(), It().who(), std::move(a).who(), a.make().who(), It().only());
	int p = a, q = It(), r = std::move(a);
	printf("%d %d %d\n", p, q, r);
	It (It::*f)() = &It::make;
	const char *(It::*g)() && = &It::who;
	printf("%d %s\n", (a.*f)().v, (It().*g)());
}
