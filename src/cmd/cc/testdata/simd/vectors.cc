#include <cstdio>
#include <cstdint>
#include <vector>
#include <immintrin.h>
struct alignas(16) Vec4 {
	union { __m128 m; float f[4]; };
	Vec4() = default;
	Vec4(__m128 v) : m(v) {}
	Vec4(float x, float y, float z, float w) : m(_mm_set_ps(w, z, y, x)) {}
	Vec4 operator+(const Vec4 &o) const { return _mm_add_ps(m, o.m); }
	Vec4 &operator*=(float s) { m = _mm_mul_ps(m, _mm_set1_ps(s)); return *this; }
	operator __m128() const { return m; }
	float operator[](int i) const { return f[i]; }
};
struct Plain { __m128 m; int tag; Plain *next; };
class Simd { __m128i v; public: explicit Simd(__m128i x) : v(x) {} Simd(int x) : v(_mm_set1_epi32(x)) {} __m128i get() const { return v; }
	friend Simd operator+(Simd a, Simd b) { return Simd(_mm_add_epi32(a.v, b.v)); } };
template <typename T> struct Tr { static const int n = 0; };
template <> struct Tr<__m128> { static const int n = 1; };
template <> struct Tr<__m128i> { static const int n = 2; };
static int ov(__m128) { return 1; }
static int ov(__m128d) { return 2; }
static int ov(__m128i) { return 3; }
template <int S> __m128i sl(__m128i v) { return _mm_slli_epi32(v, S); }
typedef int v4si __attribute__((vector_size(16)));
typedef unsigned char v16qu __attribute__((vector_size(16)));
typedef short v8hi __attribute__((vector_size(16)));
typedef double v2df __attribute__((vector_size(16)));
typedef unsigned v4su __attribute__((vector_size(16)));
static const __m128i K = _mm_set_epi32(4, 3, 2, 1);
static const v4si K2 = { 5, 6, 7 };
static v4si garr[2] = { { 1, 2, 3, 4 }, { -1, -2, -3, -4 } };
static __m128 apply(__m128 (*f)(__m128, __m128), __m128 a, __m128 b) { return f(a, b); }
static __m128 addf(__m128 a, __m128 b) { return _mm_add_ps(a, b); }
static void out(v4si v) { printf("%d %d %d %d\n", v[0], v[1], v[2], v[3]); }
static void inc(__m128i &r) { r = _mm_add_epi32(r, _mm_set1_epi32(1)); }
static __m128i fact(int n) { if (n == 0) return _mm_setzero_si128(); __m128i r = fact(n - 1); inc(r); return r; }
int main() {
	Vec4 a(1, 2, 3, 4), b = a + a; b *= 1.5f;
	printf("%g %g %g %g %zu %zu\n", b[0], b[1], b[2], b.f[3], sizeof(Vec4), alignof(Vec4));
	std::vector<Vec4> vs;
	for (int i = 0; i < 10; i++) vs.push_back(Vec4(i, i, i, i) + a);
	Vec4 s(0, 0, 0, 0); for (auto &v : vs) s = s + v;
	printf("%g %g\n", s[0], s[3]);
	Plain *p = new Plain{ _mm_set1_ps(3), 7, nullptr }; p->next = new Plain{ a.m, 8, p };
	printf("%zu %g %d %g\n", sizeof(Plain), _mm_cvtss_f32(p->next->m), p->next->tag, _mm_cvtss_f32(p->next->next->m));
	printf("%d %d %d %d %d %d\n", Tr<__m128>::n, Tr<__m128i>::n, Tr<int>::n, ov(a), ov(_mm_setzero_pd()), ov(K));
	out((v4si)(Simd(3) + Simd(K) + 4).get());
	out((v4si)sl<3>(K)); out(K2); out(garr[0] + garr[1] * 3); out(~garr[0]); out(-garr[1]);
	out(garr[0] < garr[1]); out(garr[0] == (v4si){ 1, 0, 3, 0 }); out(garr[0] << 2); out(garr[1] >> 1); out(garr[0] % 3); out(garr[1] / 2); out(garr[0] | 8); out(garr[0] & garr[1]); out(5 - garr[0]);
	v4su u = (v4su)garr[1]; out((v4si)(u > 5u)); out((v4si)(u >> 28)); out((v4si)(u / 3));
	v16qu q = { 1, 2, 3, 250 }; q += 10; q *= 3; printf("%d %d %d %d %d\n", q[0], q[1], q[2], q[3], q[15]);
	v8hi h = { 1, -2, 300 }; h = h * h >> 1; printf("%d %d %d %d\n", h[0], h[1], h[2], h[7]);
	v2df d = { 1.5, -2 }; d = d / 4 + d; d = -d; printf("%g %g %d\n", d[0], d[1], (int)(d < 0)[0]);
	int i = 0; garr[i++] += 10; out(garr[0]); printf("%d\n", i); garr[1][2] = 77; out(garr[1]);
	__m128 (*fp)(__m128, __m128) = addf; printf("%g\n", _mm_cvtss_f32(apply(fp, a, b)));
	out((v4si)fact(5));
	auto lam = [&](__m128 x) { return _mm_mul_ps(x, a); }; Vec4 r = lam(b); printf("%g %g\n", r[0], r[3]);
	__m128 arr[4]; for (int k = 0; k < 4; k++) arr[k] = _mm_set1_ps(k); _MM_TRANSPOSE4_PS(arr[0], arr[1], arr[2], arr[3]); Vec4 t = arr[2]; printf("%g %g %g %g\n", t[0], t[1], t[2], t[3]);
	alignas(16) float buf[4]; _mm_store_ps(buf, r); printf("%g %d\n", buf[2], (int)((uintptr_t)buf & 15));
	uint8_t *m = new uint8_t[16]; for (int k = 0; k < 16; k++) m[k] = k;
	__m128i e = _mm_loadl_epi64((const __m128i *)(m + 8)); out((v4si)e);
	_mm_storel_epi64((__m128i *)(m + 8), _mm_set1_epi8(9)); printf("%d %d\n", m[7], m[8]);
	const __m128i *mp = reinterpret_cast<const __m128i *>(m); out((v4si)_mm_loadu_si128(mp)); out((v4si)*mp);
	bool c = m[0] == 0; __m128i sel = c ? K : e; out((v4si)sel);
	return 0;
}
