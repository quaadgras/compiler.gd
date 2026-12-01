#include <cstdio>
namespace icu {
struct Once { int state = 0; template <typename T> friend void init(Once &, void (*)(T, int &), T, int &); friend void init(Once &, void (*)(int &), int &); template <class U> friend U twice(const U &u) { return u + u; } };
void fn(Once &o, int &e);
template <class T> void init(Once &uio, void (*fp)(T, int &), T context, int &e) { if (!uio.state) { fp(context, e); uio.state = 1; } }
inline void init(Once &uio, void (*fp)(int &), int &e) { fp(e); }
}
static icu::Once once;
static void f(long x, int &e) { e += x; }
static void g(int &e) { e *= 2; }
int main() { int e = 1; icu::init(once, f, 5L, e); icu::init(once, &f, 5L, e); init(once, &g, e); printf("%d\n", e); }
