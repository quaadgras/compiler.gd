#include <stdio.h>
#include <string.h>
#include <stdarg.h>
#include <new>
struct V3 { double x, y, z; };
struct A {
  long a = 1;
  virtual int f0() { return 0; } virtual int f1() { return 1; } virtual int f2() { return 2; }
  virtual int f3() { return 3; } virtual int f4() { return 4; } virtual int f5() { return 5; }
  virtual int f6() { return 6; } virtual int f7() { return 7; } virtual int f8() { return 8; }
  virtual int f9() { return 9; } virtual int f10() { return 10; } virtual int f11() { return 11; }
  virtual V3 vec(double k) { return V3{k, a * 1.0, 0}; }
  virtual A *self() { return this; }
  virtual int sum(int n, ...) { va_list ap; va_start(ap, n); int t = 0; while (n--) t += va_arg(ap, int); va_end(ap); return t; }
  virtual long pure() = 0;
  virtual ~A() { printf("~A\n"); }
};
struct B { long b = 2; virtual long g(const B *o) { return b + o->b; } virtual long h() { return 100; } virtual ~B() { printf("~B\n"); } };
struct C : A, B {
  long c = 3;
  int f10() override { return 110; } int f2() override { return 102; }
  V3 vec(double k) override { return V3{k, 2, c * 1.0}; }
  C *self() override { return this; }
  long pure() override { return 77; }
  long g(const B *o) override { return c + o->b + a; }
  virtual int extra(int x) { return x + c; }
  ~C() override { printf("~C\n"); }
};
struct D : C { long d = 4; long h() override { return 400 + d; } int extra(int x) override { return x * 2; } int f11() override { return 211; } };
int main() {
  D *d = new D; A *a = d; B *b = d; C *c = d;
  int (A::*pm)() = &A::f10;
  long (B::*pb)() = &B::h;
  printf("%d %d %d %d %d %d\n", a->f0(), a->f2(), a->f9(), a->f10(), a->f11(), (a->*pm)());
  V3 v = a->vec(1.5); printf("%g %g %g\n", v.x, v.y, v.z);
  printf("%d %ld %ld %ld %ld\n", a->sum(3, 1, 2, 3), a->pure(), b->g(b), b->h(), (b->*pb)());
  printf("%d %d %d\n", a->self() == a, c->self() == c, c->extra(5));
  D stack; A *sa = &stack; printf("%d %ld\n", sa->f11(), static_cast<B *>(&stack)->h());
  alignas(D) char buf[sizeof(D)]; D *m = new D; (void)buf; D *m2 = (D *)new char[sizeof(D)]; memcpy((void *)m2, (void *)m, sizeof(D));
  printf("%d %ld %ld\n", ((A *)m2)->f2(), ((B *)m2)->g(b), ((B *)m2)->h());
  delete b;
  A *arr = new D[2]; (void)arr;
  printf("OK\n");
}
