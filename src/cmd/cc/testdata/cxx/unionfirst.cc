// As unionmove.cc, with the value reached by the address of the first of the
// union's bytes (Godot's Variant::_get_obj): the member that the union holds.
// A union with a pointer member moved
// Variant move): the destination has the value, the source holds none,
// and pointers to the value taken before the move see the moved value.
#include <stdio.h>
#include <string.h>
#include <new>
struct Str {
	char *p = nullptr;
	Str(const char *s) { p = new char[strlen(s) + 1]; strcpy(p, s); }
	~Str() { delete[] p; }
};
struct V {
	int type = 0;
	union { unsigned char _mem[16]; double d; void *ptr; } _data;
	Str &s() { return *reinterpret_cast<Str *>(&_data._mem[0]); }
	V() {}
	V(const char *x) { type = 1; new (_data._mem) Str(x); }
	V(double x) { type = 2; _data.d = x; }
	void clear() { if (type == 1) s().~Str(); type = 0; }
	~V() { clear(); }
	V &operator=(V &&o) {
		if (this == &o) return *this;
		clear();
		type = o.type;
#ifdef __GD_CC__
		__cc_union_move(&_data, &o._data, sizeof(_data));
#else
		memcpy(&_data, &o._data, sizeof(_data));
#endif
		o.type = 0;
		return *this;
	}
};
// A struct of numbers in the bytes (Godot's Vector3 in a Variant), read
// through a pointer to const and written through one that is not.
struct P3 {
	float x, y, z;
};
struct W {
	int type = 0;
	union { unsigned char _mem[16]; long n; void *ptr; } _data;
	P3 &p() { return *reinterpret_cast<P3 *>(_data._mem); }
	const P3 &p() const { return *reinterpret_cast<const P3 *>(_data._mem); }
};
static float sum(const W &w) { return w.p().x + w.p().y + w.p().z; }
int main() {
	W w;
	w.p() = P3{1.5f, 2.5f, 3.0f};
	W w2 = w;
	w2.p().y = 10;
	printf("%g %g\n", sum(w), sum(w2));
	V a("hello"), b(2.5), c;
	char *before = a.s().p;
	c = static_cast<V &&>(a);
	printf("%d %d %s %d\n", a.type, c.type, c.s().p, c.s().p == before);
	c = static_cast<V &&>(b);
	printf("%d %g\n", c.type, c._data.d);
	V arr[4];
	for (int i = 0; i < 1000; i++) {
		V t(i % 2 ? "odd" : "even");
		arr[i % 4] = static_cast<V &&>(t);
	}
	for (int i = 0; i < 4; i++) printf("%s ", arr[i].s().p);
	printf("\n");
}
