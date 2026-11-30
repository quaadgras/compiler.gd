#include <cstdio>
#include <functional>
#include <unordered_map>
#include <utility>
template <>
struct std::hash<std::pair<int, int>> {
	size_t operator()(const std::pair<int, int> &p) const { return std::hash<int>()(p.first) ^ std::hash<int>()(p.second); }
};
namespace m { struct K { int a; bool operator==(const K &o) const { return a == o.a; } }; }
template <> struct std::hash<m::K> { size_t operator()(const m::K &k) const { return k.a; } };
int main() {
	std::hash<std::pair<int, int>> h;
	printf("%zu\n", h({1, 2}));
	std::unordered_map<m::K, int> u;
	u[{3}] = 4;
	printf("%d\n", u[{3}]);
}
