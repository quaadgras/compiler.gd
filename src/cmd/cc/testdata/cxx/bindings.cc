#include <cstdio>
#include <map>
#include <string>
#include <tuple>
#include <vector>
#include <functional>
struct P { int x; const char *y; };
struct D : P {};
static P mk(int i) { return {i, "mk"}; }
static std::tuple<int, std::string, double> tp() { return std::make_tuple(1, std::string("t"), 2.5); }
struct R { std::string a; std::vector<int> v; };
template <class T> int sum(const T &t) { auto [a, b] = t; return a + b; }
static int add3(int a, int b, int c) { return a * 100 + b * 10 + c; }
int main() {
	auto [x, y] = mk(3);
	printf("%d %s\n", x, y);
	x = 5;
	printf("%d\n", x);
	P p{7, "p"};
	auto &[a, b] = p;
	a++;
	printf("%d %d\n", p.x, a);
	const auto [i, s, d] = tp();
	printf("%d %s %g\n", i, s.c_str(), d);
	int arr[2] = {4, 5};
	auto &[e0, e1] = arr;
	e1 = 9;
	printf("%d %d\n", e0, arr[1]);
	std::map<std::string, int> m{{"k", 1}, {"l", 2}};
	for (const auto &[k, v] : m) printf("%s=%d ", k.c_str(), v);
	for (auto &[k, v] : m) v *= 10;
	for (auto [k, v] : m) printf("%s=%d ", k.c_str(), v);
	if (auto [it, ok] = m.insert({"z", 3}); ok) printf("%s %d\n", it->first.c_str(), it->second);
	auto l = [&] { return a + x; };
	printf("%d\n", l());
	auto &&[q, w] = mk(11);
	printf("%d %s\n", q, w);
	D dd; dd.x = 1; dd.y = "d";
	auto [m1, m2] = dd;
	printf("%d %s\n", m1, m2);
	auto [ra, rv] = R{"str", {1, 2, 3}};
	printf("%s %zu\n", ra.c_str(), rv.size());
	printf("%d\n", sum(std::make_pair(3, 4)));
	auto bd = std::bind(add3, std::placeholders::_2, 5, std::placeholders::_1);
	printf("%d\n", bd(1, 2));
	int acc = 0;
	auto be = std::bind([&](int n, const std::string &s) { acc += n; return s.size(); }, std::placeholders::_1, std::string("four"));
	std::function<size_t(int)> fn = be;
	size_t r1 = fn(3);
	printf("%zu %d\n", r1, acc);
}
