#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <new>
char victim[64];

struct A { long x = 1; virtual long f() { return x; } };
struct B : A { long y[64]; long f() override { y[10] = (long)victim + 1; return 7; } };
int main() { B *b = new B; A *a = b; char **tail = (char **)(void *)&b->y[10]; *tail = victim; a->f(); **tail = 88; if (victim[1] == 88) printf("UNSAFE: forged a pointer\n"); else printf("OK\n"); }
