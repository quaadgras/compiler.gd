#include <stdio.h>
#include <string.h>
#include <utility>
struct A { long x = 1; virtual long f() { return x; } };
struct B : A { long y[64]; long f() override { y[63] = 0x58585858; return 7; } };
struct S { A a; long k; };
struct P { long k; A a[2]; };
struct Q { S s; A a; };
B gb; A &gar = gb;
A ga[2] = { gar, gar };
S gs = { gar, 5 };
struct M { A m = gar; A n[2] = { gar, gar }; S s = { gar, 1 }; };
template <class T> T pass(T t) { return t; }
A opt(bool c, A &a, A &b) { return c ? a : b; }
int main() {
  B *b = new B; A &ar = *b; B &br = *b;
  S s = { ar, 5 }; S s2{ br, 6 }; P p = { 1, { ar, br } }; Q q = { { ar, 2 }, br };
  A *na = new A[2]{ ar, br }; S *ns = new S{ ar, 3 }; M m;
  A t1 = pass(ar); A t2 = pass<A>(br); A t3 = opt(true, ar, ar); A t4 = std::move(ar); A t5 = static_cast<A>(br); A t6 = (A)br; A t7{ br }; A t8 = { br };
  A arr[3]; arr[0] = br; arr[1] = std::move(ar); std::swap(arr[1], arr[2]);
  S sa[2] = { { ar, 1 }, { br, 2 } }; S sb[2] = { s, s2 };
  const A &cr = br; A t9 = cr; A t10(cr);
  struct L { A a; L(A &r) : a(r) {} } l(br); struct L2 { A a[2]; L2(A &r) : a{ r, r } {} } l2(br);
  long r = s.a.f() + s2.a.f() + p.a[0].f() + p.a[1].f() + q.s.a.f() + q.a.f() + na[0].f() + na[1].f() + ns->a.f() + m.m.f() + m.n[1].f() + m.s.a.f()
    + t1.f() + t2.f() + t3.f() + t4.f() + t5.f() + t6.f() + t7.f() + t8.f() + arr[0].f() + arr[1].f() + arr[2].f() + sa[0].a.f() + sa[1].a.f() + sb[1].a.f()
    + t9.f() + t10.f() + l.a.f() + l2.a[1].f() + ga[1].f() + gs.a.f();
  if (r == 32) { printf("OK\n"); return 0; }
  printf("UNSAFE: %ld\n", r);
}
