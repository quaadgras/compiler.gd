#include <cstdio>
#include <cstdlib>
#include <string>
template <class T, unsigned long N> constexpr unsigned long asz(const T (&)[N]) { return N; }
struct S { int a[3]; S(int x) { a[0] = x; a[1] = a[2] = 0; } virtual int f(const S &o) { return a[0] + o.a[0]; } };
static int run(const int *code, S *obj) {
	static const void *tab[] = { &&OP_ADD, &&OP_MUL, &&OP_LOOP, &&OP_STR, &&OP_VIRT, &&OP_END };
	static_assert(asz(tab) == 6, "ops");
	int ip = 0, acc = 0, n = 0; const char *last = "";
	goto *tab[code[ip]];
	OP_ADD: { int v = code[ip + 1]; if (v < 0) { acc -= 1; } else { acc += v; } ip += 2; goto *tab[code[ip]]; }
	OP_MUL: { int tmp = acc; for (int i = 1; i < code[ip + 1]; i++) { if (i == 5) break; if (i == 7) continue; tmp += acc; } acc = tmp; ip += 2; } goto *tab[code[ip]];
	OP_LOOP: while (true) { if (n++ < 2) { ip = 0; goto *tab[code[ip]]; } switch (n) { case 3: n = 10; break; case 10: goto done; default: acc += 1000; } if (n == 10) { do { n++; if (n == 12) goto out; } while (true); } }
	out: ip++; goto *tab[code[ip]];
	OP_STR: { std::string s("x"); for (int i = 0; i < 3; i++) { s += "yz"; if (i == 1) goto after; } after2: ; }
	goto OP_END;
	after: last = "after"; ip++; goto *tab[code[ip]];
	OP_VIRT: { S a(acc), b(3); acc = obj->f(a) + a.f(b); ip++; } goto *tab[code[ip]];
	done: puts("done");
	OP_END: printf("%d %d %s\n", acc, n, last);
	return acc;
}
int main() { S o(2); int c[] = { 0, 5, 1, 3, 0, -1, 4, 2, 3, 5 }; printf("%d\n", run(c, &o)); return 0; }
struct P2 { float x, y; }; struct T6 { float m[6]; };
struct Shape { virtual ~Shape() {} virtual P2 at(double t) const = 0; virtual T6 xf(const P2 &o) const { T6 r{ { o.x, o.y, 1, 2, 3, 4 } }; return r; } virtual std::string name() const { return "shape"; } };
struct Line : Shape { P2 a{ 1, 2 }; P2 at(double t) const override { P2 r; r.x = a.x * t; r.y = a.y * t; return r; } T6 xf(const P2 &o) const override { T6 t = Shape::xf(o); t.m[5] = 9; return t; } };
struct Other { int pad; virtual void g() {} };
struct Multi : Other, Line { P2 at(double t) const override { return { (float)t, 7 }; } };
__attribute__((noinline)) static void show(const Shape *s) { P2 p = s->at(3); T6 t = s->xf(s->at(2)); printf("%g %g %g %g %s\n", p.x, p.y, t.m[0] + t.m[1], t.m[5], s->name().c_str()); }
static P2 freef(int k) { return { (float)k, 1 }; }
struct Init { Init() { Line l; Multi m; show(&l); show(&m); Other *o = &m; Line *ll = &m; Shape *sh = ll; show(sh); P2 (*fp)(int) = freef; P2 (Shape::*mp)(double) const = &Shape::at; printf("%g %g %d\n", fp(4).x, (sh->*mp)(6).x, (void *)o != (void *)sh); int x = 0; if (x == 0) goto L; puts("no"); L: { int user = 5; while (user < 8) { if (user == 7) goto M; user++; } } M: puts("end"); } } initobj;
