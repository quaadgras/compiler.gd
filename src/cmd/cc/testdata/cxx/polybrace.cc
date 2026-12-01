#include <cstdio>
struct NC { NC() = default; NC(const NC &) = delete; };
struct F : NC { virtual ~F() = default; virtual bool ok(int x) const { return x > 2; } };
struct G : F { int k = 4; bool ok(int x) const override { return x == k; } };
struct H { F f; G g; };
static bool run(int x, const F &f = {}, const G &g = {}) { return f.ok(x) || g.ok(x); }
int main() { F f{}; G g{}; F a = {}; const F &r = G{}; H h{}; printf("%d %d %d %d %d %d %d\n", run(1), run(4), f.ok(3), g.ok(4), a.ok(1), r.ok(4), h.g.ok(4)); F *p = new G{}; printf("%d\n", p->ok(4)); }
