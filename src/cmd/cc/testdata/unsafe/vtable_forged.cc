// forged table in bytes
#include <stdio.h>
#include <string.h>
struct A { long x = 1; virtual long f() { return x; } };
int main() { A *a = new A; long fake[8] = {0}; void *t = fake; memcpy((void *)a, &t, sizeof t); printf("UNSAFE: %ld\n", a->f()); }
