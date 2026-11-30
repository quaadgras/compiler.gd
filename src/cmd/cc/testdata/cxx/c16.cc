#include <cstdint>
#include <cstdio>
#include <uchar.h>
typedef char16_t UChar; typedef int32_t UChar32;
extern "C" UChar32 *to32(UChar32 *d, int c, int *l, const UChar *s, int n, int *e) { return d; }
struct RB { bool append(const char16_t *s, int n, bool f, uint8_t a, uint8_t b, int &e) { return true; } };
wchar_t *f(wchar_t *dest, int c, int *l, const UChar *src, int n, int *e) { return (wchar_t *)to32((UChar32 *)dest, c, l, src, n, e); }
int main() { int e = 0; uint16_t m[3] = {1,2,3}; const uint16_t *mapping = m; RB b; uint8_t x = 0; printf("%d\n", b.append(reinterpret_cast<const char16_t *>(mapping) + 1, 2, true, x, x, e)); }
