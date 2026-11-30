#include <cstdio>
struct Base {
	int f(int x) { return x; }
	int g(int x) { return 10 + x; }
};
struct A : Base {
	using Base::f;
	using Base::g;
	int f(const char *s) { return 100; }
	int g(int x) { return 200 + x; }
	template <class T> int f(T *p, int n) { return 300 + n; }
};
struct B : Base {
	using Base::f;
	int f(const char *s) { return 400; }
	template <class T> int f(T *p, int n) { return 500 + n; }
};
namespace n { int h(int x) { return 600 + x; } }
namespace m { using n::h; int h(const char *) { return 700; } }
namespace k { using n::h; int h(const char *) { return 800; } }
int main() {
	A a; B b; Base s; int v = 0;
	printf("%d %d %d %d\n", a.f(1), a.f("x"), a.g(1), a.f(&v, 2));
	printf("%d %d %d\n", b.f(1), b.f("x"), b.f(&v, 2));
	printf("%d %d\n", s.f(5), s.g(5));
	printf("%d %d %d %d\n", m::h(1), m::h("x"), k::h(1), k::h("x"));
}
