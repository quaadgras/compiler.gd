#include <cstdio>
#include <memory>
#include <vector>
static bool same(const int &a, const int &b) { return a / 10 == b / 10; }
template <class F> unsigned group(const int *p, unsigned n, const F &f) { unsigned i = 0; while (++i < n && f(p[i - 1], p[i])) ; return i; }
template <class F> unsigned group2(const int *p, unsigned n, F &&f) { unsigned i = 0; while (++i < n && f(p[i - 1], p[i])) ; return i; }
struct Vec { int v[4]; int &operator[](unsigned i) { return v[i]; } const int &operator[](unsigned i) const { return v[i]; } };
struct Page {
	Vec v;
	static constexpr unsigned len() { return sizeof(v) / sizeof(v[0]); }
	auto first() const -> decltype(*&v[0]) { return v[0]; }
};
template <class K> struct Item {
	K key;
	std::pair<K, int> get() const { return std::pair<K, int>(key, 1); }
	const K &ref() const { return key; }
};
template <class T> auto use(const Item<T> &i) -> decltype(i.ref()) { return i.ref(); }
int main() {
	int x[] = {1, 2, 13, 14};
	printf("%u %u %u\n", group(x, 4, same), group(x, 4, [](const int &, const int &) { return true; }), group2(x, 4, same));
	Page p{{{5, 6, 7, 8}}};
	printf("%u %d\n", Page::len(), p.first());
	Item<std::unique_ptr<int>> it{std::make_unique<int>(3)};
	printf("%d\n", *use(it));
}
