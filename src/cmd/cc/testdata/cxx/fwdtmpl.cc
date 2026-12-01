#include <cstdio>
template <typename> struct arr;
template <typename> struct sarr;
struct { template <typename T> arr<T> operator()(T *p, unsigned n) const { return arr<T>(p, n); } } static const it{};
template <typename T> struct sarr;
template <typename T> struct arr { T *p; unsigned n; arr(T *p, unsigned n) : p(p), n(n) {} sarr<T> q() { return sarr<T>(*this); } };
template <typename T> struct sarr : arr<T> { sarr(const arr<T> &a) : arr<T>(a) {} };
struct H { sarr<const int> a; };
int main() { int x[2] = {1, 2}; printf("%u %u\n", it(x, 2).n, it(x, 2).q().n); }
