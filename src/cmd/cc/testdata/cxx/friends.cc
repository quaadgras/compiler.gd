#include <algorithm>
#include <cstdio>
#include <functional>
#include <memory>
#include <string>
namespace lib {
template <typename T> struct rel_ops {
	friend bool operator!=(const T &x, const T &y) { return !(x == y); }
	friend bool operator>(const T &x, const T &y) { return y < x; }
};
struct vec : rel_ops<vec> { int v; vec(int v) : v(v) {} bool operator==(const vec &o) const { return v == o.v; } bool operator<(const vec &o) const { return v < o.v; } };
struct wec : rel_ops<wec> { int v; wec(int v) : v(v) {} bool operator==(const wec &o) const { return v == o.v; } };
struct comp { enum err { ok, bad }; err go() { return bad; } };
}
struct TInput { int n; int next(int k) { return n + k; } void set(int v) { n = v; } };
enum { A16 = 16, D32 = 32 };
constexpr int lcm2(const int &a, const int &b) { return a > b ? a : b; }
struct alignas(std::max(8, 4)) Al { double d; };
char buf[std::max((int)A16, (int)D32)];
char buf2[std::min<int>(3, lcm2(5, 2))];
struct Q { bool restrict : 1; int *__restrict p; };
int main() {
	lib::comp c;
	printf("%d\n", c.go() != lib::comp::ok);
	lib::vec a(1), b(2);
	lib::wec w(3), x(3);
	printf("%d %d %d\n", a != b, b > a, w != x);
	TInput in{5};
	auto f = std::bind(&TInput::next, &in, std::placeholders::_1);
	std::function<int(int)> g = f;
	auto s = std::bind(&TInput::set, &in, 40);
	s();
	printf("%d %d %d\n", f(1), g(2), std::invoke(&TInput::next, in, 3));
	printf("%zu %zu %zu\n", sizeof buf, sizeof buf2, alignof(Al));
	Q q; q.restrict = true; q.p = nullptr;
	printf("%d\n", q.restrict);
}
