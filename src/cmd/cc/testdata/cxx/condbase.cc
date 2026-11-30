#include <cstdio>
#include <string>
struct NC { NC() = default; NC(const NC &) = delete; };
struct B : NC { virtual ~B() {} virtual int id() const { return 1; } int n = 1; };
struct D : B { int id() const override { return 2; } int m = 5; };
int f(const B *p) { const D d; const B &r = p ? *p : d; return r.id(); }
int main(int argc, char **) {
	B b;
	printf("%d %d\n", f(nullptr), f(&b));
	D d;
	(argc > 5 ? b : static_cast<B &>(d)).n = 7;
	(argc > 5 ? b : d).n++;
	printf("%d %d\n", b.n, d.n);
	std::string s = "s"; const std::string cs = "const";
	const std::string &q = argc > 5 ? s : cs;
	printf("%s %d\n", q.c_str(), &q == &cs);
	printf("%zu\n", (argc > 5 ? cs : s).size());
	std::string cp = argc > 5 ? cs : s; cp += "x"; printf("%s %s\n", cp.c_str(), s.c_str());
}
