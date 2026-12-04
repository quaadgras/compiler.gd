#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <new>
char victim[64];

struct A { long n = 0; virtual long f() { return n; } };
int main() { A *a = new A; A *b = new A; void *t; memcpy(&t, (void *)a, 8); memset(t, 0x41, 64); printf("UNSAFE: wrote the table, %ld\n", b->f()); }
