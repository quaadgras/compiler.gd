#include <cstdio>
#include <atomic>
#include <vector>
struct V { double x, y, z; };
struct T { const V t; double operator()(double k) { return t.x + k; } };
struct Sets { mutable std::vector<std::atomic<unsigned long>> d; Sets(unsigned n) : d(n) { for (unsigned i = 0; i < n; i++) d[i] = i; } };
template <class F> double run(F f) { return f(2); }
int main() {
	V v{1, 2, 3};
	printf("%g\n", run(T({v})));
	printf("%g\n", run(T({{4, 5, 6}})));
	Sets s(4);
	printf("%zu %lu\n", s.d.size(), s.d[3].load());
}
