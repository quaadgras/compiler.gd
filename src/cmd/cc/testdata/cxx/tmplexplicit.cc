#include <cstdio>
#include <vector>
#include <atomic>
#include <mutex>
#include <condition_variable>
#include <thread>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
static void *(*s_realloc)(void *, size_t) = realloc;
struct V { double x, y; V(double a = 0) : x(a), y(a) {} V(double a, double b) : x(a), y(b) {} operator const void *() const { return x ? this : 0; } };
inline V operator*(const V a, const V b) { return V(a.x * b.x, a.y * b.y); }
inline V operator*(double a, const V b) { return V(a * b.x, a * b.y); }
inline V operator*(const V a, double b) { return V(a.x * b, a.y * b); }
enum Color { Red = 1, Green = 2 };
enum Flag { F1 = 1, F2 = 2 };
inline Flag operator|(Flag a, Flag b) { return Flag(int(a) | int(b) | 64); }
template <typename T, int N> struct CS;
template <typename T, int N> struct S { T *p; S(T *q) : p(q) {} };
template <typename T, int N> struct CS { const T *p; CS(const S<T, N> &s) : p(s.p) {} };
struct Ex { template <int N> int f(const CS<float, N> &s); template <template <typename> class C, int N> int f(const CS<float, N> &s); };
template <int N> int Ex::f(const CS<float, N> &s) { return N; }
template <template <typename> class C, int N> int Ex::f(const CS<float, N> &s) { return N + int(sizeof(C<char>)); }
template int Ex::f(const CS<float, 3> &s);
template <typename T> struct Comb { T t[3]; };
template int Ex::f<Comb>(const CS<float, 4> &s);
struct Ec {
	int n = 0;
	template <int N> void protect(const CS<float, N> &s) { n += N + int(s.p[0]); }
	template <template <typename> class C, int N> void find(CS<float, N> s, int k) { n += k * N + int(sizeof(C<float>)); }
	template <int N> void find(const CS<float, N> &s) { n += 1000 * N; }
	template <int N> void apply(S<float, N> s) const { s.p[0] += N; }
};
template <template <typename> class C, int N> void go(const S<float, N> &s, Ec &e) { e.protect<N>(s); e.find<N>(s); e.find<C, N>(s, 2); e.apply<N>(s); }
template <int N> struct PM {
	template <int K> static int pre(float o[4][K], const int p[4][K], const float w[K]) { int t = 0; for (int i = 0; i < 4; i++) for (int j = 0; j < K; j++) { o[i][j] = p[i][j] * w[j]; t += p[i][j]; } return t; }
};
template <typename T> class Vec3 { public: T a[3]; T &X() { return a[0]; } };
class M {
public:
	M() : m_p(), n(3) {}
	bool IsInside(const Vec3<double> &pt) const { return pt.a[0] > 0; }
	double ComputeDiagBB();
	Vec3<double> &ComputeCenter(void);
	const std::vector<int> &Pts() const { return v; }
	Vec3<double> m_p; int n; std::vector<int> v;
};
Vec3<double> &M::ComputeCenter(void) { m_p.a[0] = n; return m_p; }
struct BV { float f[4]; operator float *() { return f; } operator const float *() const { return f; } };
template <int N> int qc(const int *const *m, int k) { return m[0][k] + N; }
template <int K> static int dimc(const int p[4][K]) { return K; }
int main() {
	int row[2] = {7, 8}; int *rows[1] = {row}; int *const *rp = rows; printf("%d\n", qc<1>(rp, 1));

	int one = 3;
	Color c = Color((one == 3) * Red); printf("%d %d %d\n", c, Red * one + Green * 2, int(F1 | F2));
	V v = 2 * V(1, 2) * 3; printf("%g %g\n", v.x, v.y);
	float d[2] = {5, 6}; S<float, 3> s(d); Ec e; go<Comb, 3>(s, e); printf("%d %g\n", e.n, d[0]);
	float o[4][3]; int p[4][3] = {{1, 2, 3}, {4, 5, 6}}; float w[3] = {1, 2, 3};
	int pr = PM<1>::pre<3>(o, p, w); printf("%d %g\n", pr, o[1][2]);
	printf("%d\n", dimc(p));
	M m; printf("%g\n", m.ComputeCenter().X());
	Ex ex; printf("%d %d\n", ex.f(CS<float, 3>(s)), ex.f<Comb>(CS<float, 4>(S<float, 4>(d))));
	BV b = {}; b[0] = 2; b[1] = b[0] + 1; if (b[0] != 0) b[0] = 1 / b[0]; const BV &cb = b; printf("%g %g %g\n", b[0], cb[1], *b);
	char *q = (char *)s_realloc(0, 4); q[0] = 1; free(q);
}
