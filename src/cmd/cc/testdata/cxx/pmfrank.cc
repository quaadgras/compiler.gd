#include <cstdio>
#include <functional>
#include <type_traits>
struct TI { int n; int next(int k) { return n + k; } int c() const { return n; } };
template <class F> void chk(F &&f) { printf("%d %d\n", std::is_member_function_pointer_v<F>, std::is_member_function_pointer_v<std::decay_t<F>>); }
int main() {
	TI in{5};
	auto a = &TI::next; auto b = &TI::c;
	printf("%d %d\n", std::is_member_function_pointer_v<decltype(a)>, std::is_member_function_pointer_v<decltype(b)>);
	chk(&TI::next); chk(a); chk(b);
	TI *p = &in;
	printf("%d %d\n", (p->*a)(1), (in.*b)());
	printf("%d\n", std::invoke(&TI::next, in, 3));
	printf("%d\n", std::invoke(b, p));
}
template <class T> struct Ref { T v; Ref(T v) : v(v) {} operator T &() { return v; } };
template <class F> struct Map { mutable Ref<F> f; Map(F f) : f(f) {} Map end() const { return Map(f); } int call(TI &t) { F g = f; return (t.*g)(1); } };
template <class F> Map<F> mk(F &&f) { return Map<F>(f); }
struct MkRun { MkRun() { TI t{7}; auto m = mk(&TI::next); printf("%d %d\n", m.call(t), m.end().call(t)); } } mkrun;
