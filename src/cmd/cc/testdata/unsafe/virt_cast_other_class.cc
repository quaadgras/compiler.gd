#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <new>
char victim[64];

struct X { long n = 0; virtual long f(long *p) { *p = 0x58; return 1; } };
struct Y { long n; virtual long g(long v) { return v; } };
int main() { X *x = new X; Y *y = (Y *)(void *)x; long r = y->g((long)victim + 4096 * 4096); printf("UNSAFE: %ld\n", r); }
