#include <atomic>
#include <cstdio>
#include <cstdlib>
#include <memory>
#include <string>
#include <tuple>
#include <utility>
struct T { int v; T(int v) : v(v) {} int get(int k) { return v + k; } };
template <class X> struct Ref {
	X *p;
	Ref() : p(nullptr) {}
	Ref(X *p) : p(p) {}
	Ref(const Ref &o) : p(o.p) {}
	Ref(Ref &&o) noexcept : p(o.p) { o.p = nullptr; }
	operator X *() const { return p; }
	X *operator->() const { return p; }
};
struct H : private Ref<T> { H(T *t) : Ref<T>(t) {} H(H &&o) noexcept : Ref<T>(std::move(o)) {} bool ok() const { return p != nullptr; } };
struct Idx { int i; operator int() const { return i; } };
struct Key { int k; Key(int k) : k(k) {} };
struct Contact : Key { int c; Contact(int k, int c) : Key(k), c(c) {} };
struct Settings { int s; };
struct Val { int s; Val() : s(0) {} explicit Val(const Settings &x) : s(x.s) {} };
int main() {
	T t(5);
	Ref<T> r(&t);
	int (T::*pm)(int) = &T::get;
	printf("%d %d\n", (r->*pm)(3), r->v);
	H h(&t); H g(std::move(h));
	printf("%d %d\n", h.ok(), g.ok());
	int a[3] = {1, 2, 3}; std::atomic<unsigned> ai{2}; Idx ix{1};
	printf("%d %d\n", a[ai], a[ix]);
	if (t.v == 5)
		Ref<T> tmp = new T(6);
	else
		int unused = 3;
	for (int i = 0; i < 2; i++)
		std::string s = "x";
	Contact c(7, 8); Settings s{9};
	std::pair<Key, Val> p(c, s);
	printf("%d %d\n", p.first.k, p.second.s);
	std::pair<std::string, std::unique_ptr<int>> q(std::piecewise_construct, std::forward_as_tuple("str"), std::forward_as_tuple(std::make_unique<int>(4)));
	std::pair<std::string, int> q2(std::piecewise_construct, std::forward_as_tuple(3, 'z'), std::forward_as_tuple());
	printf("%s %d %s %d\n", q.first.c_str(), *q.second, q2.first.c_str(), q2.second);
	char *al = (char *)alloca(8); al[0] = 'k'; printf("%c\n", al[0]);
}
