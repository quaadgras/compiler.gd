#include <cstdio>
#include <string>
struct C { int a; std::string s; C(int a, const char *s) : a(a), s(s) {} C(const C &o) : a(o.a + 100), s(o.s) {} };
struct Arr { C e[2]; };
struct Arr2 { int n; C e[2]; int k; };
C mk(int i) { return C(i, "m"); }
int main() {
	Arr a = {mk(1), mk(2)};
	Arr b{C(3, "x"), C(4, "y")};
	C c(5, "z");
	Arr d = {c, c};
	Arr2 q = {9, mk(1), c, 8};
	printf("%d %d %d %d %d %d %d %d %d %d\n", a.e[0].a, a.e[1].a, b.e[0].a, b.e[1].a, d.e[0].a, d.e[1].a, q.n, q.e[0].a, q.e[1].a, q.k);
	for (const C &x : {mk(1), c}) printf("%d %s\n", x.a, x.s.c_str());
}
