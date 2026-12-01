#include <cstdint>
#include <cstdlib>
#include <cstdio>
#include <cstring>
#include <new>
#include <string>
#include <utility>
struct P { const char *n; P *next; int k; P(const char *n, int k) : n(n), next(nullptr), k(k) {} P(const P &o) : n(o.n), next(o.next), k(o.k + 100) {} ~P() { printf("~%s%d ", n, k); } };
template <class T, unsigned N> class SA {
	struct alignas(T) St { uint8_t d[sizeof(T)]; };
	static_assert(sizeof(T) == sizeof(St) && alignof(T) == alignof(St), "x");
	unsigned n = 0;
	St e[N];
public:
	~SA() { for (T *p = reinterpret_cast<T *>(e), *end = p + n; p < end; ++p) p->~T(); }
	void push(const T &v) { new (&e[n++]) T(v); }
	template <class... A> void emplace(A &&...a) { new (&e[n++]) T(std::forward<A>(a)...); }
	T &operator[](unsigned i) { return reinterpret_cast<T &>(e[i]); }
	unsigned size() const { return n; }
	T *begin() { return reinterpret_cast<T *>(e); }
	T *end() { return begin() + n; }
};
template <class T, int N> struct Local { bool in = false; alignas(T) uint8_t b[N * sizeof(T)]; T *get() { in = true; return reinterpret_cast<T *>(b); } bool is(const void *p) const { return p >= b && p < b + sizeof b; } };
struct alignas(16) Big { float f[4]; P *p; };
SA<P, 4> g;
struct Holder { int a; Local<P, 2> l; std::string s; Local<Big, 1> big; Local<int, 4> ints; };
int main() {
	g.emplace("g", 1); g.push(P("h", 2));
	g[0].next = &g[1];
	printf("| %s %d %u\n", g[0].next->n, g[0].next->k, g.size());
	{
		SA<P, 3> s; s.emplace("s", 1); s.emplace("t", 2); s[1].next = &g[0];
		for (P &p : s) printf("%s ", p.n);
		printf("%s\n", s[1].next->next->n);
	}
	printf("\n");
	SA<P *, 4> sp; sp.push(&g[0]); sp.emplace(&g[1]); printf("%s%s\n", sp[1]->n, sp[0]->n);
	SA<std::string, 4> ss; ss.emplace("a string that is long enough"); ss.push("b"); SA<int, 3> si; si.push(4);
	printf("%s %s %d\n", ss[0].c_str(), ss[1].c_str(), si[0]);
	Holder *h = new Holder{}; h->s = "hs";
	P *p = h->l.get(); new (p) P("l", 1); new (p + 1) P("m", 2); p[0].next = &p[1];
	Big *b = h->big.get(); new (b) Big{{1, 2, 3, 4}, p};
	h->ints.get()[2] = 9;
	printf("%d %d %s %s %d %zu\n", h->l.is(p), h->l.is(&g), h->l.get()->next->n, h->big.get()->p->next->n, h->ints.get()[2], sizeof(h->l.b));
	p[0].~P(); p[1].~P(); delete h; printf("\n");
	fflush(stdout); _Exit(0);
}
