#include <stdio.h>
#include <string.h>
struct A { long x = 1; virtual long f() { return x; } };
struct B : A { long y[64]; long f() override { y[63] = 0x58585858; return 7; } };
struct S { A a; long k; };
struct P { long k; A a[2]; };
A ret(A &r) { return r; }
S rets(S &r) { return r; }
long byval(A a) { return a.f(); }
long bys(S s) { return s.a.f(); }
int main() {
  B *b = new B; A &ar = *b; S *sb = (S *)(void *)b;
  A a1 = ar; A a2(ar); A a3; a3 = ar; A a4 = ret(ar); A arr[2] = { ar, ar };
  auto lam = [ar]() mutable { return ar.f(); };
  auto lam2 = [=]() mutable { A c = ar; return c.f(); };
  S s1; S s2 = s1; s2 = s1; S s3 = rets(s1); P p1; P p2 = p1; p2 = p1;
  A *pa = new A(ar); A tern = (b->x ? ar : a1);
  long r = a1.f() + a2.f() + a3.f() + a4.f() + arr[0].f() + arr[1].f() + lam() + lam2() + byval(ar) + bys(s1) + s2.a.f() + s3.a.f() + p2.a[1].f() + pa->f() + tern.f();
  if (r == 15) { printf("OK\n"); return 0; }
  printf("UNSAFE: %ld\n", r);
}
