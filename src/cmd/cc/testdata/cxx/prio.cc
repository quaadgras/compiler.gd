#include <cstdio>
#include <type_traits>
template <unsigned P> struct prio : prio<P - 1> {};
template <> struct prio<0> {};
struct F {
	template <class T> static auto impl(T t, prio<2>) -> decltype(t.size(), 1) { return 2; }
	template <class T> static auto impl(T t, prio<1>) -> decltype(t.len(), 1) { return 1; }
	template <class T> static int impl(T t, prio<0>) { return 0; }
	static int plain(prio<0>) { return 0; }
	template <class U = int> static auto plain(prio<1>) -> decltype(U(), 1) { return 1; }
};
struct A {}; struct B : A {}; struct C : B {};
int g(A *) { return 1; } int g(B *) { return 2; } int g(void *) { return 3; }
int h(const A &) { return 1; } int h(const B &) { return 2; }
struct S { int size() { return 1; } int len() { return 1; } };
struct L { int len() { return 1; } };
int main() {
	C c;
	printf("%d %d %d %d %d %d %d\n", F::impl(S(), prio<16>()), F::impl(L(), prio<16>()), F::impl(3, prio<16>()), F::plain(prio<16>()), g(&c), h(c), g((A *)&c));
	auto fp = +[](int x) { return x * 2; };
	printf("%d %d\n", fp(4), (+[] { return 3; })());
}
