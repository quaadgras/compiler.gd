#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <new>
char victim[64];

struct A { long x = 1; virtual long f() { return x; } };
struct B : A { long y[64]; long f() override { y[63] = 0x58585858; return 7; } };
int main() { B *b = new (malloc(sizeof(B))) B; A *a = (A *)realloc((void *)b, sizeof(A)); char *spray[32]; for (int i = 0; i < 32; i++) { spray[i] = (char *)malloc(512); memset(spray[i], 0, 512); } long r = a->f(); printf("UNSAFE: %ld\n", r); }
