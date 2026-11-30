#include <cstdio>
#include <string>
#include <tuple>
#include <vector>
#include <array>
std::tuple<int, std::string> f(int x) { return std::make_tuple(x, std::string("hi")); }
std::tuple<std::vector<int>, std::vector<int>> g() {
	std::vector<int> a{1, 2}, b{3};
	return std::make_tuple(a, b);
}
int main() {
	auto t = f(3);
	printf("%d %s\n", std::get<0>(t), std::get<1>(t).c_str());
	std::get<0>(t) = 9;
	std::get<1>(t) += "!";
	printf("%d %s\n", std::get<0>(t), std::get<1>(t).c_str());
	std::vector<int> a, b;
	std::tie(a, b) = g();
	printf("%zu %zu %d\n", a.size(), b.size(), b[0]);
	int x; std::string s;
	std::tie(x, s) = f(8);
	printf("%d %s\n", x, s.c_str());
	std::tie(x, s) = std::make_pair(4, "pair");
	printf("%d %s\n", x, s.c_str());
	printf("%zu\n", std::tuple_size<decltype(t)>::value);
	std::array<std::tuple<bool, size_t, int *>, 2> arr = {std::make_tuple(true, (size_t)7, &x), std::make_tuple(false, (size_t)8, &x)};
	for (const auto &e : arr) { (*std::get<2>(e))++; printf("%d %zu %d\n", std::get<0>(e), std::get<1>(e), x); }
	std::tuple<int, char, double> u(1, 'c', 2.5), v(u);
	printf("%d %d\n", u == v, u < std::make_tuple(1, 'd', 0.0));
	std::tuple<int *, int *> n = std::make_tuple(nullptr, nullptr);
	printf("%d\n", std::get<0>(n) == nullptr);
}
