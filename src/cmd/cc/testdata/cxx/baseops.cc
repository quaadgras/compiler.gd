#include <cstdio>
template <class I, class Item> struct iter_t {
	const I *thiz() const { return static_cast<const I *>(this); }
	I *thiz() { return static_cast<I *>(this); }
	Item operator*() const { return thiz()->item(); }
	Item operator*() { return thiz()->item(); }
	I &operator++() & { thiz()->next(); return *thiz(); }
	I operator++() && { thiz()->next(); return *thiz(); }
	I operator++(int) { I c(*thiz()); ++*thiz(); return c; }
};
template <class T> struct arr : iter_t<arr<T>, T &> {
	T *p; unsigned n;
	arr(T *p, unsigned n) : p(p), n(n) {}
	arr(const arr &) = default;
	T &item() const { return *p; }
	void next() { p++; n--; }
	T *operator&() const { return p; }
	template <typename U> operator U *() const { return p; }
};
int main() {
	int x[3] = {1, 2, 3};
	arr<int> a(x, 3);
	int f = *a++;
	const arr<int> c(x, 2);
	printf("%d %d %d\n", f, *a, *c);
}
