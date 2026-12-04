// table stored through void **
#include <stdio.h>
struct A { long x = 1; virtual long f() { return x; } };
struct B { long *p; virtual long f() { return *p; } };
int main() { A *a = new A; B *b = new B; void **wa = (void **)a, **wb = (void **)b; *wa = *wb; a->x = 0x41414141; printf("UNSAFE: %ld\n", a->f()); }
