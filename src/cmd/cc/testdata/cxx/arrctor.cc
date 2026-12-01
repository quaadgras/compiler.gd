#include <cstdio>
#include <initializer_list>
struct B { int n; B() { n = 5; } ~B() { printf("~%d ", n); } };
struct A : B { A() : B() {} A(const A &) {} A(std::initializer_list<int>) {} };
int f(int k) {
	A a[2];
	A b;
	A c[2] = {};
	for (int i = 0; i < 2; i++) {
		A d[2][2];
		k += d[i][1].n;
		if (k > 100)
			goto out;
	}
	k += a[0].n + a[1].n + b.n + c[1].n;
out:
	return k;
}
void run();
int main() { printf("%d\n", f(1)); run(); }
struct Color { float r, g, b, a = 1; };
struct M { Color c[2]; A x[2]; int k; };
Color tbl[3];
struct D { int n; D() { n = 5; } };
static D glob[2][2];
namespace ns { Color in[2]; struct S { static Color st[2]; static inline Color si[2]; }; Color S::st[2]; }
template <class T> struct H { static T v[2]; };
template <class T> T H<T>::v[2];
int g() { static Color s[2]; s[0].a += 1; return (int)s[0].a; }
void run() { printf("%g %d %g %g %g %g\n", tbl[2].a, glob[1][1].n, ns::in[1].a, ns::S::st[1].a, ns::S::si[0].a, H<Color>::v[1].a); g(); printf("%d\n", g()); M m; printf("%g %d\n", m.c[1].a, m.x[1].n); Color l[3]; for (int i = 0; i < 2; i++) { Color q[2]; q[0].a += i; printf("%g %g ", q[0].a, l[i].a); } puts(""); }
