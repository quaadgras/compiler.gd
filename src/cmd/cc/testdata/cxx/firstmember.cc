// A pointer to a struct or an array converted to a pointer to its first
// member or element is that member's address (firstMember).
#include <new>
#include <stdio.h>
struct V { float x, y, z, w; };
struct M { V a[40]; int n; };
template <class T, int N> struct SA {
	struct alignas(T) Storage { T mData[1]; };
	unsigned mSize = 0;
	Storage mElements[N];
	T *begin() { return reinterpret_cast<T *>(mElements); }
	T *end() { return reinterpret_cast<T *>(mElements) + mSize; }
	void push(const T &v) { new (&mElements[mSize++]) T(v); }
};
struct Head { int kind; double d; };
struct Msg { Head h; char body[100]; };
int main() {
	SA<M, 4> s; M m{}; m.n = 7; m.a[3].y = 2.5f; s.push(m); m.n = 9; s.push(m);
	int t = 0; for (M *p = s.begin(); p != s.end(); ++p) t += p->n + (int)p->a[3].y;
	Msg msg{}; msg.h.kind = 3; Head *h = (Head *)&msg; int *k = (int *)&msg; V arr[2][3] = {}; float *f = (float *)arr;
	f[1] = 4; printf("%d %d %d %g %g\n", t, h->kind, *k, arr[0][0].y, *(float *)&arr[0]);
}
