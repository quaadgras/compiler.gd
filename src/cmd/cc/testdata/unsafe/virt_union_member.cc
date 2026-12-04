// union of two classes: construct B, then call through A member
#include <stdio.h>
#include <new>
struct A { long x = 1; virtual long f() { return x; } };
struct C { long *p; virtual long f() { return *p; } };
union U { A a; C c; U() {} };
int main() { U *u = new U; new (&u->a) A; u->a.x = 0x41414141; printf("UNSAFE: %ld\n", u->c.f()); }
