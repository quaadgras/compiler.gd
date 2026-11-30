#include <cstdio>
static int add(int a, int b) { return a + b; }
typedef int (*fp)(int, int);
struct S { fp f; S(const fp &g) : f(g) {} };
int main() { fp p = add; S s(p), t(add); const fp &r = add; printf("%d %d %d\n", s.f(1, 2), t.f(3, 4), r(5, 6)); }
