#include <cstdio>
#include <type_traits>
#include <utility>
struct Big { int a[4]; Big() : a{1, 2, 3, 4} {} Big(const Big &o) { a[0] = o.a[0]; puts("copy"); } };
struct First { template <class V> auto operator()(const V &v) const -> decltype((v.first)) { return v.first; } };
struct First2 { template <class V> decltype(auto) operator()(const V &v) const { return (v.first); } };
template <class K, class V, class G> int get(const V &v) { const K &k = G()(v); return k.a[0]; }
int main() {
	std::pair<const Big, int> p;
	std::pair<Big, int> q;
	printf("%d\n", get<Big, std::pair<const Big, int>, First>(p));
	printf("%d\n", get<Big, std::pair<Big, int>, First>(q));
	printf("%d\n", get<Big, std::pair<Big, int>, First2>(q));
	int i = 0;
	const int c = 0;
	printf("%d%d%d%d\n", std::is_same<decltype((i)), int &>::value, std::is_same<decltype((c)), const int &>::value,
		std::is_same<decltype((p.first)), const Big &>::value, std::is_same<decltype(p.first), const Big>::value);
}
