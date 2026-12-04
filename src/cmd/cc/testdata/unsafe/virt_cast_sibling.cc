#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <new>
char victim[64];

struct R { long n = 0; virtual long r() { return 0; } };
struct C : R { virtual long g(long v) { return v; } };
struct D : R { virtual long h(long *p) { *p = 0x58; return 1; } };
int main() { D *d = new D; C *c = (C *)(void *)d; long r = c->g(0x41414141); printf("UNSAFE: %ld\n", r); }
