#include <cstdio>
#include <type_traits>
#include <utility>
#include <vector>
// decltype: of a name, the type it was declared with; of any other
// lvalue, a reference.
struct S { int m; int &r; const int c; static int st; int f(); int &g(); };
int S::st;
int fn(int);
int &lv();
int &&xv();
template <class T> struct Name { static const char *n() { return "T"; } };
template <class T> struct Name<T &> { static const char *n() { return "T&"; } };
template <class T> struct Name<T &&> { static const char *n() { return "T&&"; } };
template <class T> struct Name<const T &> { static const char *n() { return "const T&"; } };
template <class T> struct Name<const T> { static const char *n() { return "const T"; } };
#define N(...) printf("%s: %s\n", #__VA_ARGS__, Name<decltype(__VA_ARGS__)>::n())
template <class T> void dep(T t, T &u, const T &v) {
	N(t); N((t)); N(u); N(v); N(t.m); N((t.m)); N(v.m); N((v.m)); N(t.r); N(t.c); N(t.f()); N(t.g());
	N(std::move(t)); N(std::forward<T>(t)); N(std::move(t).m); N((std::move(t).m));
}
template <class C> auto at(C &c, int i) -> decltype(c[i]) { return c[i]; }
template <class C> decltype(auto) at2(C &c, int i) { return c[i]; }
template <class C> decltype(auto) at3(C &c, int i) { auto v = c[i]; return v; }
decltype(auto) paren() { static int x = 5; return (x); }
int main() {
	int i = 0, *p = &i, a[3] = {};
	int &r = i;
	int &&rr = 4;
	const int c = 3;
	S s{1, i, 2};
	S *sp = &s;
	N(i); N((i)); N(r); N((r)); N(rr); N((rr)); N(c); N((c)); N(*p); N(p); N(a[0]); N(i + 1); N(i = 2); N(++i); N(i++);
	N(lv()); N(xv()); N(fn(1)); N(s.m); N((s.m)); N(sp->r); N(sp->c); N(S::st); N((S::st)); N("abc"); N(static_cast<int &&>(i));
	N(true ? i : i); N(S{1, i, 2}); N(nullptr); 
	auto l = [i, &r] { printf("%s %s %s\n", Name<decltype(i)>::n(), Name<decltype(r)>::n(), Name<decltype((i))>::n()); };
	l();
	dep(s, s, s);
	std::vector<int> v{1, 2, 3};
	at(v, 1) = 7;
	at2(v, 2) = 8;
	printf("%d %d %d\n", v[1], v[2], at3(v, 0));
	paren()++;
	printf("%d\n", paren());
	decltype(auto) q = (i);
	decltype(v)::value_type z = 3;
	decltype(v[0]) e = v[0];
	e = 9;
	printf("%d %d\n", v[0], z + q * 0);
}
