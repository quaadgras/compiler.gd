#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <stdint.h>
struct A { long x = 1; virtual long f() { return x; } virtual long g() { return 2; } };
struct B { long *p; virtual long f() { return *p; } };
static void done(A *a) { long r = a->f(); printf("UNSAFE: called, %ld\\n", r); }

int main() { A *a = new A; B *b = new B; (void)b; A *t = (A *)realloc(a, 4096); memcpy((void *)t, (void *)b, 2); a = t; done(a); }
