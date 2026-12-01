#include <cstdio>
#include <iterator>
#include <utility>
enum class ET { A, B, C };
static constexpr ET all[] = {ET::A, ET::B, ET::C};
static constexpr unsigned N = unsigned(std::size(all));
template <class K, class V> class HM {
public:
	class Iterator {
	public:
		const HM *m; unsigned b;
		Iterator &operator++();
		K &operator*();
		bool operator!=(const Iterator &o) const;
		struct Deep { int f() const; int x; };
		static int count;
	};
	Iterator begin();
	Iterator end();
	K d[N];
};
template <class K, class V> typename HM<K, V>::Iterator HM<K, V>::begin() { return Iterator{this, 0}; }
template <class K, class V> typename HM<K, V>::Iterator HM<K, V>::end() { return Iterator{this, N}; }
template <class K, class V> K &HM<K, V>::Iterator::operator*() { return const_cast<HM *>(m)->d[b]; }
template <class K, class V> typename HM<K, V>::Iterator &HM<K, V>::Iterator::operator++() { ++b; return *this; }
template <class K, class V> bool HM<K, V>::Iterator::operator!=(const Iterator &o) const { return b != o.b; }
template <class K, class V> int HM<K, V>::Iterator::Deep::f() const { return x + (int)sizeof(V); }
template <class K, class V> int HM<K, V>::Iterator::count = 5;
struct Ref { int *p; Ref(int *p) : p(p) {} Ref(const Ref &o) : p(o.p) { ++*p; } Ref(Ref &&o) : p(o.p) { o.p = nullptr; } };
class JH : private Ref { public: JH(const JH &) = default; JH(JH &&o) noexcept : Ref(std::move(o)) {} explicit JH(int *p) : Ref(p) {} bool ok() const { return p != nullptr; } JH &operator=(const JH &) = default; };
int tab[N][N];
int main() {
	HM<int, long> h; for (unsigned i = 0; i < N; i++) h.d[i] = i * 10;
	for (int &x : h) printf("%d ", x);
	HM<int, long>::Iterator::Deep d; d.x = 1; printf("%d %d\n", d.f(), HM<int, long>::Iterator::count);
	int c = 0; JH a(&c); JH b(a); JH e(std::move(a)); printf("%d %d %d %d\n", c, a.ok(), b.ok(), e.ok());
	for (unsigned i = 0; i < N; i++) for (unsigned j = 0; j < N; j++) tab[i][j] = i + j;
	printf("%zu %d\n", sizeof tab / sizeof(int), tab[2][2]);
}
