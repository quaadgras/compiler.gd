#include <cstdio>
extern "C" {
typedef struct Tex {
	int classId;
	struct Tex_vtbl *vtbl;
	struct Tex_other *other;
} Tex;
typedef void (*Destroy)(Tex *);
struct Tex_vtbl { Destroy destroy; };
}
namespace ns {
struct A {
	struct Later *l;
	int get();
};
struct Later { int x; };
int A::get() { return l->x; }
}
struct B {
	struct In;
	struct In *i;
	struct In { int y; };
};
static void d(Tex *t) { printf("destroy %d\n", t->classId); }
int main() {
	Tex_vtbl v = {d};
	Tex t = {4, &v, nullptr};
	(&t)->vtbl->destroy(&t);
	ns::Later l = {6};
	ns::A a = {&l};
	B::In in = {8};
	B b = {&in};
	printf("%d %d\n", a.get(), b.i->y);
}
