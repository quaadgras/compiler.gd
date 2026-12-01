#include <cstdio>
struct L {
	struct Nest; struct Heap;
	class Pay { public: template <typename T> T *get(); template <class A> int vis(A a) const; template <typename T> T *emplace(); void *p; int k; };
	struct Nest { int n = 1; };
	struct Heap { int h = 2; };
	Pay pay;
	int run();
};
template <class T> int kind(); template <> int kind<L::Nest>() { return 0; } template <> int kind<L::Heap>() { return 1; }
int L::run() { pay.k = 1; Heap h; pay.p = &h; Heap *q = pay.get<Heap>(); Nest *r = pay.get<Nest>(); return (q ? q->h : 0) * 10 + (r ? 1 : 0) + pay.vis(3); }
template <typename T> T *L::Pay::get() { return k == kind<T>() ? static_cast<T *>(p) : nullptr; }
template <class A> int L::Pay::vis(A a) const { return k + a; }
int main() { L l; printf("%d\n", l.run()); }
