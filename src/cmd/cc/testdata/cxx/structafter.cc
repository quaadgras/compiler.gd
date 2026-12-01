#include <cstdio>
template <typename Type, typename TObject> static inline const Type &After(const TObject &X) { puts("const"); return *reinterpret_cast<const Type *>(&X + 1); }
template <typename Type, typename TObject> static inline Type &After(TObject &X) { puts("mut"); return *reinterpret_cast<Type *>(&X + 1); }
void hfree(void *p) { printf("free %d\n", *(int *)p); }
template <class A> struct apply_t { apply_t(A a) : a(a) {} void operator()(void *p) { a(p); } A a; };
struct {
	template <class A> apply_t<A> operator()(A &&a) const { puts("ref"); return apply_t<A>(a); }
	template <class A> apply_t<A &> operator()(A *a) const { puts("ptr"); return apply_t<A &>(*a); }
} static const ap{};
int main() {
	int x[3] = {1, 2, 3};
	int &r = After<int>(x[0]);
	r = 5;
	const int *c = x;
	const int &s = After<int>(c[1]);
	printf("%d %d\n", x[1], s);
	ap(hfree)(x);
	ap([](void *p) { printf("l %d\n", *(int *)p); })(x);
}
