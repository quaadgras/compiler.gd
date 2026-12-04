// other hierarchy with the same layout
#include <stdio.h>
#include <string.h>
struct A { long *p; virtual long f() { return *p; } };
struct X { long n = 0x4141414141; virtual long f() { return n; } };
struct Y { long n; virtual long f() { return n; } virtual long *q() { return (long *)n; } };
int main() { X *x = new X; A a0; long v = 5; a0.p = &v; memcpy((void *)x, (void *)&a0, sizeof(void *)); printf("UNSAFE: %ld\n", x->f()); }
