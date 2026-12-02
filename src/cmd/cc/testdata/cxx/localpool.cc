// A large local passed to a virtual function is moved to the heap and taken
// from its declaration's pool: each one starts zeroed, in loops and in
// recursion, and the ones that live at the same time are different objects.
#include <stdio.h>
#include <string.h>
struct Collector { virtual void add(int v) = 0; virtual ~Collector() {} };
struct Big : Collector {
	int n = 0; long sum = 0; int vals[2000]; Collector *next = nullptr;
	void add(int v) override { if (n < 2000) vals[n++] = v; sum += v; if (next) next->add(v); }
};
struct Text : Collector {
	char buf[65535]; // a size that is not whole words
	int n = 0;
	void add(int v) override { buf[n++ % sizeof buf] = 'a' + v % 26; }
};
struct Shape {
	virtual void collide(Collector &c, int k) const { for (int i = 0; i < k; i++) c.add(i); }
	virtual void fill(char *b, int n) const { for (int i = 0; i < n; i++) b[i * 1000] = 'a' + i; }
};
Collector *kept;
long pair(const Shape &s, int k, int depth) {
	Big c; // 8 KB, passed to a virtual call: on the heap
	if (c.n != 0 || c.sum != 0 || c.next) printf("not fresh %d %ld\n", c.n, c.sum);
	s.collide(c, k);
	long r = c.sum + c.n;
	if (depth > 0) { Big inner; inner.next = &c; s.collide(inner, 3); r += pair(s, k + 1, depth - 1) + inner.sum + c.sum; }
	{ Text t; if (t.n) printf("text not fresh\n"); s.collide(t, k); t.buf[sizeof t.buf - 1] = 1; r += t.n + (k ? t.buf[0] : 0); }
	{ char raw[65535]; s.fill(raw, k % 60 + 1); r += raw[0] + raw[(k % 60) * 1000]; }
	for (int j = 0; j < 3; j++) { Big l; if (l.n) printf("loop not fresh\n"); s.collide(l, j); r += l.sum; }
	return r;
}
int main() {
	Shape s; long t = 0;
	for (int i = 0; i < 2000; i++) t += pair(s, i % 50, i % 4);
	printf("%ld\n", t);
}
