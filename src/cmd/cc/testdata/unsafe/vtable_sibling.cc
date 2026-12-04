// base table on a derived object is fine; derived call through base ptr of sibling
#include <stdio.h>
#include <string.h>
struct A { long x = 1; virtual long f() { return x; } };
struct B : A { long *p; long f() override { return *p; } };
struct C : A { long n = 0x41414141; long f() override { return n; } };
int main() { B *b = new B; C *c = new C; memcpy((void *)c, (void *)b, 8); A *a = c; printf("UNSAFE: %ld\n", a->f()); }
