#include <cstdio>
#include <type_traits>
struct V { static constexpr int value = 4; typedef long type; enum { E = 5 }; static int f(int x) { return x + 1; } };
template <int N> struct I { static constexpr int n = N; };
template <class T> struct Z { static constexpr int n = sizeof(T); };
template <class T> struct is { template <class U> static std::true_type t(U *); static std::false_type t(...); static constexpr bool value = decltype(t((T *)0))::value; };
int main() {
	V v;
	printf("%d %d %d %d\n", decltype(v)::value, (int)decltype(v)::E, decltype(v)::f(2), I<decltype(v)::value>::n);
	printf("%d %d\n", Z<decltype(v)::type>::n, is<int>::value);
}
