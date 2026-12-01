#include <cstdio>
#include <string>
#include <vector>
#include <set>
struct M { int k; }; struct V { double x, y; };
static int hull(const std::vector<M> &m) { return 1; }
static int hull(const std::vector<V> &v) { return 2; }
int main() {
	M a{1}, b{2}; V v{1, 2};
	printf("%d %d %d\n", hull({a, b}), hull({v, v}), hull({a, b, a}));
	int x[3] = {1, 2, 3}; std::vector<int> i(x, x + 3), j(i.begin(), i.end()), k(3, 4); std::string s("abc", 2), t(s.begin(), s.end()), u(3, 'x'); std::set<int> st(x, x + 2);
	printf("%zu %zu %d %s %s %s %zu\n", i.size(), j.size(), k[2], s.c_str(), t.c_str(), u.c_str(), st.size());
	i.assign(2, 9); j.insert(j.begin(), x, x + 2); printf("%d %zu\n", i[1], j.size());
}
