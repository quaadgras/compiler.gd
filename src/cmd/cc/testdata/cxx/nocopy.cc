#include <cstdio>
struct NonCopyable { NonCopyable() = default; NonCopyable(const NonCopyable &) = delete; void operator=(const NonCopyable &) = delete; };
struct Coll : NonCopyable { float f; Coll() : f(1) {} virtual ~Coll() {} virtual void hit(int) = 0; };
int run(Coll &c) { c.hit(3); return 0; }
struct Sys { int v; };
int main() {
	class My : public Coll {
	public:
		My(Sys &s, int w) : sys(s), w(w) {}
		virtual void hit(int x) override { w += x + sys.v; }
		Sys &sys; int w;
	};
	Sys s{4};
	My m(s, 5);
	run(m);
	printf("%d\n", m.w);
}
struct Filt : NonCopyable { virtual ~Filt() {} virtual bool ok(int) const { return true; } };
struct DFilt : public Filt { DFilt(int a, int b) : a(a), b(b) {} bool ok(int x) const override { return x == a; } int a, b; };
struct Psys { int v; DFilt get(int l) const { return DFilt(v, l); } };
int run2(Psys &p) { const DFilt d = p.get(3); DFilt e = p.get(4); return d.ok(7) * 10 + e.b; }
struct Run2 { Run2() { Psys p{7}; printf("%d\n", run2(p)); } } run2obj;
