#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <new>
char victim[64];

struct A { long n = 3; virtual long f() { return n; } virtual ~A() {} };
int main() { A *a = new A; A *b = (A *)malloc(sizeof(A)); memcpy((void *)b, (void *)a, sizeof(A)); A c; memcpy((void *)&c, (void *)a, sizeof(A)); A *d = new A; memcpy((void *)d, (void *)b, sizeof(A)); static A s; memcpy((void *)&s, (void *)a, sizeof(A));
 long r = b->f() + c.f() + d->f() + s.f() + b->f(); if (r == 15) { printf("OK\n"); return 0; } printf("bad %ld\n", r); }
