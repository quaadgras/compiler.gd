#include <cstddef>
#include <cstdio>
#include <cstdlib>
#include <string>
#include <vector>
struct alignas(16) V4 { float f[4]; V4() : f{1, 2, 3, 4} {} };
struct alignas(16) Q4 { union { V4 *unused; float g[4]; }; Q4() : g{5, 6, 7, 8} {} };
struct Shape { virtual ~Shape() {} virtual int id() const { return 3; } int n = 9; };
struct Body { V4 pos; V4 box[2]; const Shape *shape; Body *next = nullptr; unsigned long u = 4; float fr = 0.5f; unsigned char fl : 3; unsigned char g : 5; Body(const Shape *s) : shape(s), fl(5), g(17) {} };
struct alignas(32) Deep { char c; Body b; std::string s; alignas(16) int *p; short t; Deep(const Shape *sh) : c('c'), b(sh), s("deep"), p(new int(7)), t(8) {} };
struct Derived : Body { int extra = 11; std::vector<int> v{1, 2, 3}; using Body::Body; };
static Shape gs;
static Body gb(&gs);
int main() {
	printf("%zu %zu %zu %zu\n", sizeof(Body), alignof(Body), offsetof(Body, shape), alignof(Deep));
	printf("%d %g %g %d %d %lu\n", gb.shape->id(), gb.pos.f[2], gb.box[1].f[3], gb.fl, gb.g, gb.u);
	Body *h = new Body(&gs); h->next = &gb; h->pos.f[0] = 42;
	Deep d(&gs); d.b.next = h;
	printf("%c %s %d %d %g %d\n", d.c, d.s.c_str(), *d.p, d.t, d.b.next->pos.f[0], d.b.next->next->shape->n);
	Deep *e = new Deep(d); e->s += "er"; e->b.shape = nullptr; printf("%s %s %d\n", d.s.c_str(), e->s.c_str(), d.b.shape != nullptr);
	Derived x(&gs), y(x); y.v.push_back(4); y.next = &x;
	printf("%zu %zu %d %d %d\n", x.v.size(), y.v.size(), y.extra, y.next->shape->id(), (int)(sizeof(Derived) % 16));
	std::vector<Body> bs; for (int i = 0; i < 10; i++) { bs.push_back(Body(&gs)); bs.back().u = i; bs.back().next = &gb; }
	printf("%lu %d\n", bs[7].u, bs[3].next->shape->id());
	Body *raw = (Body *)malloc(sizeof(Body) * 3); new (raw + 1) Body(&gs); printf("%d %g\n", raw[1].shape->id(), raw[1].box[0].f[1]);
	delete e->p; delete e; delete h; free(raw);
}
