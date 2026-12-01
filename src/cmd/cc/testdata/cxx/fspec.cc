#include <cstdio>
#include <cstring>
#include <string>
struct A {}; struct L { struct N { int n = 1; }; struct H { int h = 2; }; };
template <class T> int kind() { return -1; }
template <> int kind<A>() { return 0; }
template <> inline int kind<int>() { return 1; }
template <> int kind<L::H>();
template <class T> int k2() { return kind<T>(); }
template <class T> const char *name(const T &) { return "T"; }
template <> const char *name(const int &) { return "int"; }
template <> const char *name<char *>(char *const &) { return "char*"; }
template <class T> const char *name(T *) { return "T*"; }
template <> const char *name(double *) { return "double*"; }
template <class To, class From> To conv(From f) { return To(f); }
template <> std::string conv<std::string, int>(int x) { return std::to_string(x) + "!"; }
template <> std::string conv(bool b) { return b ? "yes" : "no"; }
template <int N> int pow2() { return 2 * pow2<N - 1>(); }
template <> int pow2<0>() { return 1; }
struct P {
	int k; void *p;
	template <class T> T *get();
	template <class T> int sz() const { return sizeof(T); }
	template <class T, class... R> int count(R...) { return sizeof...(R); }
	template <class T> static int st(T) { return 1; }
};
template <> L::N *P::get() { return k == 0 ? (L::N *)p : nullptr; }
template <> L::H *P::get() { return k == 1 ? (L::H *)p : nullptr; }
template <> int P::sz<A>() const { return 100 + k; }
template <> int P::st(double) { return 2; }
namespace ns { template <class T> struct V { T v; }; template <class T> int f(V<T>) { return 1; } template <> int f(V<int> x) { return x.v; } template <class T> int g(); }
template <> int ns::g<char>() { return 77; }
template <class T> bool eq(T a, T b) { return a == b; }
template <> bool eq(const char *a, const char *b) { return !strcmp(a, b); }
int main() {
	printf("%d %d %d %d %d\n", kind<A>(), k2<int>(), k2<L::H>(), kind<float>(), pow2<5>());
	int i = 0; char c, *cp = &c; double d; float f; std::string s;
	printf("%s %s %s %s %s %s\n", name(i), name(f), name<char *>(cp), name(&f), name(&d), name(s));
	printf("%s %s %d\n", conv<std::string>(5).c_str(), conv<std::string>(true).c_str(), conv<int>(2.5));
	L::H h; P p{1, &h};
	printf("%d %d %d %d %d %d\n", p.get<L::H>()->h, p.get<L::N>() == nullptr, p.sz<A>(), p.sz<double>(), P::st(1), P::st(1.0));
	char x[] = "ab", y[] = "ab";
	printf("%d %d %d %d\n", ns::f(ns::V<int>{9}), ns::f(ns::V<char>{9}), ns::g<char>(), eq((const char *)x, (const char *)y));
}
template <> int kind<L::H>() { return 2; }
