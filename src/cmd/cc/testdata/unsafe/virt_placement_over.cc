// destroyed and reused storage: placement new of another class over a live pointer
#include <stdio.h>
#include <new>
struct A { long x = 0x41414141; virtual long f() { return x; } };
struct C { long *p; virtual long g() { return *p; } };
int main() { C *c = new C; A *a = new ((void *)c) A; printf("UNSAFE: %ld\n", c->g()); }
