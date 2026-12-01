#include <cstdio>
template <class P, class I = unsigned> struct M { P p; I i; bool merge(); int plain() { return 1; } static int st(); M &operator+=(int); };
using MG = M<float>; using MG64 = M<double, unsigned long>;
template <> bool MG64::merge(); template <> int MG64::st(); template <> int MG::plain();
int use(MG64 &m) { return m.merge() + m.plain() + MG64::st(); }
template <class P, class I> static bool doit(M<P, I> &m) { m.i += sizeof(P); return m.i > 4; }
template <> bool MG::merge() { return doit(*this); }
template <> bool MG64::merge() { return doit(*this); }
template <> int MG64::st() { return 7; }
template <> int MG::plain() { return 50; }
template <> MG &MG::operator+=(int x) { i += x; return *this; }
template <> int M<int, int>::st() { return 9; }
int main() { MG a{1, 0}; MG64 b{2, 3}; bool x = a.merge(), y = b.merge(); a += 10; printf("%d %d %u %lu %d %d %d\n", x, y, a.i, b.i, use(b), a.plain(), M<int, int>::st()); }
