#include <cstdio>
namespace n {
const char *const A = "aaa";
const char *const B = "bbb";
const char *const list[] = {A, B, A};
static const float w[2][3] = {{1, 2, 3}, {4, 5, 6}};
struct M { int n; const float *p; } const ms[] = {{2, (const float *)w}, {3, (const float *)w[1]}};
static const struct { const char *s; int k; } tab[] = {{A, 1}, {list[1], 2}};
static int base = 7;
static int copy = base + 1;
}

struct Early { Early() { printf("early %s %g\n", n::list[1], n::ms[1].p[0]); } } early;
int main() { printf("%s %s %g %s %s %d %d\n", n::list[0], n::list[2], n::ms[0].p[4], n::tab[0].s, n::tab[1].s, n::copy, n::list[0][0]); }
