// A view of an array of C++'s as a slice of Go's (__go_SliceOf): the
// elements are checked once, and an index is Go's.
#include <stdio.h>
#include <stdlib.h>
#ifdef __GD_CC__
#include <__go_slice>
#endif
struct V {
	int t;
	const char *s;
};
template <class T> struct View {
#ifdef __GD_CC__
	std::__go_slice<T> s;
	View(T *p, size_t n) { std::__go_SliceOf(&s, p, n); }
	T &operator[](size_t i) { return *std::__go_SliceAt(&s, i); }
#else
	T *p;
	View(T *p, size_t n) : p(p) {}
	T &operator[](size_t i) { return p[i]; }
#endif
};
int main() {
	V *a = (V *)malloc(sizeof(V) * 8);
	for (int i = 0; i < 8; i++) {
		a[i].t = i;
		a[i].s = i % 2 ? "odd" : "even";
	}
	View<V> v(a, 8);
	long sum = 0;
	for (int k = 0; k < 100; k++)
		for (size_t i = 0; i < 8; i++)
			sum += v[i].t;
	v[3].t = 40;
	printf("%ld %d %s %s\n", sum, a[3].t, v[4].s, v[5].s);
	V on_stack[4] = {{1, "a"}, {2, "b"}, {3, "c"}, {4, "d"}};
	View<V> w(on_stack, 4);
	w[2].s = "z";
	printf("%d %s %s\n", w[0].t + w[3].t, on_stack[2].s, w[1].s);
	View<V> none(nullptr, 0);
	double *d = (double *)malloc(sizeof(double) * 16);
	for (int i = 0; i < 16; i++)
		d[i] = i * 0.5;
	View<double> dv(d, 16);
	printf("%g\n", dv[15] + dv[1]);
	free(d);
	free(a);
	return 0;
}
