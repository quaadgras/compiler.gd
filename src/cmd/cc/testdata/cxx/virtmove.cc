#include <stdio.h>
#include <stdlib.h>
#include <utility>
#include <new>
struct A { long x = 1; virtual long f() { return x; } };
struct B : A { long y[64]; long f() override { y[63] = 0x58585858; return y[63]; } };
struct W { A a; long k; };
union U { A a; B b; U() {} };
int main() { W *w = new W; B *b = new B; W *wb = (W *)(void *)b; A t(std::move(*(A *)b)); A arr[2]; arr[0] = *b; W w2 = *w; U *u = new U; new (&u->b) B; new (&u->a) A;
 long r = w->a.f() + t.f() + arr[0].f() + w2.a.f() + u->a.f(); if (r == 5) { printf("OK\n"); return 0; } printf("UNSAFE: %ld\n", r); }
