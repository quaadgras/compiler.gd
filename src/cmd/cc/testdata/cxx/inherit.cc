#include <cstdio>
#include <string>
#include <utility>
struct B {
	int a; std::string s;
	B() : a(1), s("def") {}
	B(int a, const char *s = "dflt") : a(a), s(s) {}
	explicit B(std::string &&m) : a(9), s(std::move(m)) {}
	B(double d) : a((int)d), s("double") {}
	bool operator==(const B &o) const { return a == o.a; }
};
struct D : B {
	using B::B;
	int m = 42;
	std::string t = "member";
	D(double d, int k) : B(d), m(k) {}
};
template <class T> struct TB { T v; TB(const T &x, int y) : v(x + y) {} virtual ~TB() {} virtual int f() { return 1; } };
template <class T> struct TD : public TB<T> {
	using Base = TB<T>;
	using Base::Base;
	using Base::operator=;
	int f() override { return 2; }
};
struct It : B { using B::operator ==; bool operator==(int x) const { return a == x; } };
template <class O> struct Holder { struct S { O o; int n; }; static_assert(alignof(S) == alignof(O), "aligned"); };
struct Outer { class Job { public: virtual ~Job() {} void *p; int n; }; Holder<Job> h; };
int main() {
	D d0, d1(5), d2(6, "six"), d3(std::string("moved")), d4(2.5), d5(3.5, 7);
	for (D *d : {&d0, &d1, &d2, &d3, &d4, &d5}) printf("%d %s %d %s\n", d->a, d->s.c_str(), d->m, d->t.c_str());
	D c = d2;
	printf("%d %s\n", c.a, c.s.c_str());
	TD<int> t(3, 4);
	printf("%d %d\n", t.v, t.f());
	TB<int> *p = &t;
	printf("%d\n", p->f());
	It i; printf("%d %d\n", i == 1, i == B());
	printf("%zu\n", sizeof(Holder<Outer::Job>::S));
}
