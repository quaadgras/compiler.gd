#include <cstdio>
struct Triv { int a; };
template <class T> struct Arr { T *e; int n; void pop() { e[--n].~T(); } T &back() { return e[n - 1]; } T *next() { n--; return e + n; } };
int main() {
	int x[3] = {1, 2, 3}; int *p[3] = {x, x + 1, x + 2}; Triv t[3] = {{1}, {2}, {3}};
	Arr<int> a{x, 3}; a.pop(); Arr<int *> b{p, 3}; b.pop(); b.pop(); Arr<Triv> c{t, 3}; c.pop();
	c.next()->~Triv();
	int *q = x; typedef int I; q++->~I(); (*q++).~I();
	printf("%d %d %d %d\n", a.n, b.n, c.n, *q);
}
