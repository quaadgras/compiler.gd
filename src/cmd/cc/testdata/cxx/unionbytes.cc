// A pointer to a union's bytes converted to a pointer to a number in them,
// as Godot's Variant does with _mem (unionNumberCast).
#include <stdio.h>
struct Obj { int id; };
struct V {
	int type = 0;
	union { unsigned char _mem[16]; Obj *o; double d; } _data;
	long long &i() { return *reinterpret_cast<long long *>(_data._mem); }
	const double *dp() const { return reinterpret_cast<const double *>(&_data._mem[0]); }
	float *fp() { return (float *)&_data; }
	unsigned *up() { return (unsigned *)&_data._mem; }
};
int main() {
	V v; v.i() = 0x4010000000000000LL; printf("%g ", *v.dp()); v.fp()[1] = 0; v.fp()[0] = 1.5f; printf("%g %x ", v.fp()[0], v.up()[1]);
	Obj o{3}; v._data.o = &o; printf("%d\n", v._data.o->id);
}
