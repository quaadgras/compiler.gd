#include <cstdio>
#include <type_traits>
static int add(int a, int b) { return a + b; }
template <class F> struct H { F f; H(const F &f) : f(f) {} };
template <class F> H<std::decay_t<F>> mk(F &&f) { return H<std::decay_t<F>>(static_cast<F &&>(f)); }
template <class F> int call(F &&f) { return f(1, 2); }
int main() { auto h = mk(add); printf("%d %d %d\n", h.f(3, 4), call(add), mk(&add).f(5, 6)); }
