#include <cstdint>
#include <cstdio>
#include <new>
struct Sup { virtual ~Sup() {} virtual int f() const = 0; };
struct S1 final : Sup { const char *n; int k; S1(const char *n, int k) : n(n), k(k) {} int f() const override { return k + n[0]; } };
struct S2 final : Sup { int k; const S1 *o; float v[4]; S2(int k, const S1 *o) : k(k), o(o), v{1, 2, 3, 4} {} int f() const override { return k + o->k; } };
class Buf { public: alignas(16) uint8_t d[256]; };
struct alignas(16) Buf2 { uint8_t d[128]; };
static const Sup *get(int i, Buf &b) { static S1 s("s", 1); if (i & 1) return new (&b) S2(i, &s); return new (&b) S1("z", i); }
static int run(int i) { Buf a, b; Buf2 c; const Sup *x = get(i, a), *y = get(i + 1, b); S1 *w = new (c.d) S1("w", 3); return x->f() + y->f() * 1000 + w->f(); }
int main() { for (int i = 0; i < 4; i++) printf("%d ", run(i)); printf("%zu %zu\n", sizeof(Buf), sizeof(Buf2)); }
