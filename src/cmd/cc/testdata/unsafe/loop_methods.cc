#include <cstdio>
#include <cstdlib>
static volatile int vn; /* defeats constant folding */
[[noreturn]] static void unsafe(const char *what) { printf("UNSAFE: %s\n", what); exit(0); }
template <class T> struct Array {
	T *p; int n;
	explicit Array(int n) : p(new T[n]()), n(n) {}
	T &operator[](int i) { return p[i]; }
	T *begin() { return p; }
	T *end() { return p + n; }
};
struct V { float x, y, z; V *next; };
int main() {
	Array<V> a(40);
	float s = 0;
	for (V &v : a) { v.x += 1; s += v.x; }
	a.n = 40 + (vn = 1);
	for (V &v : a) { v.y = 2; s += v.y; }
	vn = (int)s;
	unsafe("a range loop went past the end of a new[]");
}
