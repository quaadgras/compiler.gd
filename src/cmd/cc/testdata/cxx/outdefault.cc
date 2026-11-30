#include <cstdio>
#include <memory>
#include <utility>
struct Node { int v; Node(int v) : v(v) {} ~Node() { printf("~Node %d\n", v); } };
class M {
	std::shared_ptr<Node> n;
public:
	M();
	~M();
	M(M &&) noexcept;
	M &operator=(M &&) noexcept;
	M(const M &);
	M &operator=(const M &);
	int v() const { return n ? n->v : -1; }
};
M::M() : n{std::make_shared<Node>(7)} {}
M::~M() = default;
M::M(M &&) noexcept = default;
M &M::operator=(M &&) noexcept = default;
M::M(const M &o) : n(o.n) {}
M &M::operator=(const M &) = default;
struct Pod {
	int a; const char *s;
	Pod() noexcept;
	Pod(const Pod &);
	Pod(int x) : a(x), s("p") {}
};
Pod::Pod() noexcept = default;
Pod::Pod(const Pod &) = default;
int main() {
	M a;
	M b(std::move(a));
	printf("%d %d\n", a.v(), b.v());
	M c(b);
	a = std::move(c);
	printf("%d %d\n", a.v(), c.v());
	c = a;
	printf("%d %d\n", a.v(), c.v());
	Pod p(3);
	Pod q(p);
	printf("%d %s\n", q.a, q.s);
}
