#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <new>
char victim[64];

struct A { long n = 0x41; virtual long f() { return n; } };
struct B { long *p; virtual long g() { return *p; } };
struct H { A a; }; struct K { B b; };
int main() { H *h = new H; K *k = new K; *(H *)(void *)k = *h; printf("UNSAFE: %ld\n", k->b.g()); }
