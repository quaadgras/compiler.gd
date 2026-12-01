// The calls of every intrinsic with values that are special, as
// internal/c23/simd has them. (The bits of a NaN are not compared: an
// instruction that has two operands that are one gives either.)
#include <stdio.h>
#include <string.h>
#include <nmmintrin.h>
static const unsigned int raw[][4] = {
	{0x3f800000, 0xc0000000, 0x40490fdb, 0x00000000}, {0x80000000, 0x7f800000, 0xff800000, 0x3f000000},
	{0x7fc00000, 0x3f800000, 0x4f000000, 0xcf000001}, {0x01020384, 0xf0e0d0c0, 0x7fff8000, 0xffff0001},
	{0x00000001, 0x80000000, 0x00000003, 0xfffffffd}, {0xdeadbeef, 0x00010203, 0x8f9fafbf, 0x12345678},
	{0x40200000, 0xc0200000, 0x3fc00000, 0xbf000000}, {0x00000000, 0x40000000, 0x00000000, 0xc0080000},
	{0x00000000, 0x7ff80000, 0x00000000, 0x41e00000}, {0x00000000, 0x43e00000, 0x9999999a, 0x3fb99999}};
#define N ((int)(sizeof raw / sizeof raw[0]))
static __m128i vi(int k) { return _mm_loadu_si128((const __m128i *)raw[k]); }
static __m128 vs(int k) { return _mm_castsi128_ps(vi(k)); }
static __m128d vd(int k) { return _mm_castsi128_pd(vi(k)); }
static float ff(int k) { float f; memcpy(&f, raw[k], 4); return f; }
static double fd(int k) { double f; memcpy(&f, raw[k], 8); return f; }
static int fi(int k) { return (int)raw[k][0]; }
static long long fl(int k) { long long f; memcpy(&f, raw[k], 8); return f; }
static void ps(__m128 v) { unsigned b[4]; memcpy(b, &v, 16); for (int i = 0; i < 4; i++) if ((b[i] & 0x7fffffff) > 0x7f800000 && b[i] != 0xffffffff) printf(" nan"); else printf(" %08x", b[i]); printf("\n"); }
static void pd(__m128d v) { unsigned long long b[2]; memcpy(b, &v, 16); for (int i = 0; i < 2; i++) if ((b[i] & 0x7fffffffffffffffULL) > 0x7ff0000000000000ULL && b[i] != ~0ULL) printf(" nan"); else printf(" %016llx", b[i]); printf("\n"); }
static void pi(__m128i v) { unsigned b[4]; memcpy(b, &v, 16); for (int i = 0; i < 4; i++) printf(" %08x", b[i]); printf("\n"); }
static void pn(long long v) { printf(" %lld\n", v); }
static void pf(double v) { if (v != v) printf(" nan\n"); else printf(" %.17g\n", v); }
static void t0(void) {
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_add_ps"); ps(_mm_add_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sub_ps"); ps(_mm_sub_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mul_ps"); ps(_mm_mul_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_div_ps"); ps(_mm_div_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_ps"); ps(_mm_min_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_ps"); ps(_mm_max_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) { printf("mm_sqrt_ps"); ps(_mm_sqrt_ps(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_rcp_ps"); ps(_mm_rcp_ps(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_rsqrt_ps"); ps(_mm_rsqrt_ps(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_add_ss"); ps(_mm_add_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sub_ss"); ps(_mm_sub_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mul_ss"); ps(_mm_mul_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_div_ss"); ps(_mm_div_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_ss"); ps(_mm_min_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_ss"); ps(_mm_max_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) { printf("mm_sqrt_ss"); ps(_mm_sqrt_ss(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_rcp_ss"); ps(_mm_rcp_ss(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_rsqrt_ss"); ps(_mm_rsqrt_ss(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_and_ps"); ps(_mm_and_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_or_ps"); ps(_mm_or_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_xor_ps"); ps(_mm_xor_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_andnot_ps"); ps(_mm_andnot_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpeq_ps"); ps(_mm_cmpeq_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmplt_ps"); ps(_mm_cmplt_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmple_ps"); ps(_mm_cmple_ps(vs(k), vs(j))); }
}
static void t1(void) {
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpgt_ps"); ps(_mm_cmpgt_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpge_ps"); ps(_mm_cmpge_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpneq_ps"); ps(_mm_cmpneq_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnlt_ps"); ps(_mm_cmpnlt_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnle_ps"); ps(_mm_cmpnle_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpngt_ps"); ps(_mm_cmpngt_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnge_ps"); ps(_mm_cmpnge_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpunord_ps"); ps(_mm_cmpunord_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpord_ps"); ps(_mm_cmpord_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpeq_ss"); ps(_mm_cmpeq_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmplt_ss"); ps(_mm_cmplt_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmple_ss"); ps(_mm_cmple_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpgt_ss"); ps(_mm_cmpgt_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpge_ss"); ps(_mm_cmpge_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpneq_ss"); ps(_mm_cmpneq_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnlt_ss"); ps(_mm_cmpnlt_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnle_ss"); ps(_mm_cmpnle_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpngt_ss"); ps(_mm_cmpngt_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnge_ss"); ps(_mm_cmpnge_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpunord_ss"); ps(_mm_cmpunord_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpord_ss"); ps(_mm_cmpord_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comieq_ss"); pn(_mm_comieq_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comineq_ss"); pn(_mm_comineq_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comilt_ss"); pn(_mm_comilt_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comile_ss"); pn(_mm_comile_ss(vs(k), vs(j))); }
}
static void t2(void) {
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comigt_ss"); pn(_mm_comigt_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comige_ss"); pn(_mm_comige_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpacklo_ps"); ps(_mm_unpacklo_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpackhi_ps"); ps(_mm_unpackhi_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_movelh_ps"); ps(_mm_movelh_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_movehl_ps"); ps(_mm_movehl_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_move_ss"); ps(_mm_move_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) { printf("mm_shuffle_ps"); ps(_mm_shuffle_ps(vs((k + 0) % N), vs((k + 3) % N), 0));printf("mm_shuffle_ps"); ps(_mm_shuffle_ps(vs((k + 0) % N), vs((k + 3) % N), 1));printf("mm_shuffle_ps"); ps(_mm_shuffle_ps(vs((k + 0) % N), vs((k + 3) % N), 2));printf("mm_shuffle_ps"); ps(_mm_shuffle_ps(vs((k + 0) % N), vs((k + 3) % N), 3));printf("mm_shuffle_ps"); ps(_mm_shuffle_ps(vs((k + 0) % N), vs((k + 3) % N), 27));printf("mm_shuffle_ps"); ps(_mm_shuffle_ps(vs((k + 0) % N), vs((k + 3) % N), 78));printf("mm_shuffle_ps"); ps(_mm_shuffle_ps(vs((k + 0) % N), vs((k + 3) % N), 147));printf("mm_shuffle_ps"); ps(_mm_shuffle_ps(vs((k + 0) % N), vs((k + 3) % N), 228));printf("mm_shuffle_ps"); ps(_mm_shuffle_ps(vs((k + 0) % N), vs((k + 3) % N), 255)); }
	for (int k = 0; k < N; k++) { printf("mm_movemask_ps"); pn(_mm_movemask_ps(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_setzero_ps"); ps(_mm_setzero_ps()); }
	for (int k = 0; k < N; k++) { printf("mm_set_ss"); ps(_mm_set_ss(ff((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_set1_ps"); ps(_mm_set1_ps(ff((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_set_ps"); ps(_mm_set_ps(ff((k + 0) % N), ff((k + 3) % N), ff((k + 6) % N), ff((k + 9) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_setr_ps"); ps(_mm_setr_ps(ff((k + 0) % N), ff((k + 3) % N), ff((k + 6) % N), ff((k + 9) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtss_f32"); pf(_mm_cvtss_f32(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtss_si32"); pn(_mm_cvtss_si32(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvttss_si32"); pn(_mm_cvttss_si32(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvttss_si64"); pn(_mm_cvttss_si64(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtss_si64"); pn(_mm_cvtss_si64(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cvtsi32_ss"); ps(_mm_cvtsi32_ss(vs(k), fi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cvtsi64_ss"); ps(_mm_cvtsi64_ss(vs(k), fl(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_add_pd"); pd(_mm_add_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sub_pd"); pd(_mm_sub_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mul_pd"); pd(_mm_mul_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_div_pd"); pd(_mm_div_pd(vd(k), vd(j))); }
}
static void t3(void) {
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_pd"); pd(_mm_min_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_pd"); pd(_mm_max_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) { printf("mm_sqrt_pd"); pd(_mm_sqrt_pd(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_add_sd"); pd(_mm_add_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sub_sd"); pd(_mm_sub_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mul_sd"); pd(_mm_mul_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_div_sd"); pd(_mm_div_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_sd"); pd(_mm_min_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_sd"); pd(_mm_max_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sqrt_sd"); pd(_mm_sqrt_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_and_pd"); pd(_mm_and_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_or_pd"); pd(_mm_or_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_xor_pd"); pd(_mm_xor_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_andnot_pd"); pd(_mm_andnot_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpeq_pd"); pd(_mm_cmpeq_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmplt_pd"); pd(_mm_cmplt_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmple_pd"); pd(_mm_cmple_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpgt_pd"); pd(_mm_cmpgt_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpge_pd"); pd(_mm_cmpge_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpneq_pd"); pd(_mm_cmpneq_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnlt_pd"); pd(_mm_cmpnlt_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnle_pd"); pd(_mm_cmpnle_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpngt_pd"); pd(_mm_cmpngt_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnge_pd"); pd(_mm_cmpnge_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpunord_pd"); pd(_mm_cmpunord_pd(vd(k), vd(j))); }
}
static void t4(void) {
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpord_pd"); pd(_mm_cmpord_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpeq_sd"); pd(_mm_cmpeq_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmplt_sd"); pd(_mm_cmplt_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmple_sd"); pd(_mm_cmple_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpgt_sd"); pd(_mm_cmpgt_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpge_sd"); pd(_mm_cmpge_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpneq_sd"); pd(_mm_cmpneq_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnlt_sd"); pd(_mm_cmpnlt_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnle_sd"); pd(_mm_cmpnle_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpngt_sd"); pd(_mm_cmpngt_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpnge_sd"); pd(_mm_cmpnge_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpunord_sd"); pd(_mm_cmpunord_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpord_sd"); pd(_mm_cmpord_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comieq_sd"); pn(_mm_comieq_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comineq_sd"); pn(_mm_comineq_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comilt_sd"); pn(_mm_comilt_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comile_sd"); pn(_mm_comile_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comigt_sd"); pn(_mm_comigt_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_comige_sd"); pn(_mm_comige_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpacklo_pd"); pd(_mm_unpacklo_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpackhi_pd"); pd(_mm_unpackhi_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_move_sd"); pd(_mm_move_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) { printf("mm_shuffle_pd"); pd(_mm_shuffle_pd(vd((k + 0) % N), vd((k + 3) % N), 0));printf("mm_shuffle_pd"); pd(_mm_shuffle_pd(vd((k + 0) % N), vd((k + 3) % N), 1));printf("mm_shuffle_pd"); pd(_mm_shuffle_pd(vd((k + 0) % N), vd((k + 3) % N), 2));printf("mm_shuffle_pd"); pd(_mm_shuffle_pd(vd((k + 0) % N), vd((k + 3) % N), 3)); }
	for (int k = 0; k < N; k++) { printf("mm_movemask_pd"); pn(_mm_movemask_pd(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_setzero_pd"); pd(_mm_setzero_pd()); }
}
static void t5(void) {
	for (int k = 0; k < N; k++) { printf("mm_set_sd"); pd(_mm_set_sd(fd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_set1_pd"); pd(_mm_set1_pd(fd((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_set_pd"); pd(_mm_set_pd(fd(k), fd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_setr_pd"); pd(_mm_setr_pd(fd(k), fd(j))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtsd_f64"); pf(_mm_cvtsd_f64(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtsd_si32"); pn(_mm_cvtsd_si32(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvttsd_si32"); pn(_mm_cvttsd_si32(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtsd_si64"); pn(_mm_cvtsd_si64(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvttsd_si64"); pn(_mm_cvttsd_si64(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cvtsd_ss"); ps(_mm_cvtsd_ss(vs(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cvtss_sd"); pd(_mm_cvtss_sd(vd(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cvtsi32_sd"); pd(_mm_cvtsi32_sd(vd(k), fi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cvtsi64_sd"); pd(_mm_cvtsi64_sd(vd(k), fl(j))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtpd_ps"); ps(_mm_cvtpd_ps(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtps_pd"); pd(_mm_cvtps_pd(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtpd_epi32"); pi(_mm_cvtpd_epi32(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvttpd_epi32"); pi(_mm_cvttpd_epi32(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepi32_pd"); pd(_mm_cvtepi32_pd(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtps_epi32"); pi(_mm_cvtps_epi32(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvttps_epi32"); pi(_mm_cvttps_epi32(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepi32_ps"); ps(_mm_cvtepi32_ps(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_castps_si128"); pi(_mm_castps_si128(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_castps_pd"); pd(_mm_castps_pd(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_castpd_ps"); ps(_mm_castpd_ps(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_castpd_si128"); pi(_mm_castpd_si128(vd((k + 0) % N))); }
}
static void t6(void) {
	for (int k = 0; k < N; k++) { printf("mm_castsi128_ps"); ps(_mm_castsi128_ps(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_castsi128_pd"); pd(_mm_castsi128_pd(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_add_epi8"); pi(_mm_add_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_add_epi16"); pi(_mm_add_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_add_epi32"); pi(_mm_add_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_add_epi64"); pi(_mm_add_epi64(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sub_epi8"); pi(_mm_sub_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sub_epi16"); pi(_mm_sub_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sub_epi32"); pi(_mm_sub_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sub_epi64"); pi(_mm_sub_epi64(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_adds_epi8"); pi(_mm_adds_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_adds_epi16"); pi(_mm_adds_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_adds_epu8"); pi(_mm_adds_epu8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_adds_epu16"); pi(_mm_adds_epu16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_subs_epi8"); pi(_mm_subs_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_subs_epi16"); pi(_mm_subs_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_subs_epu8"); pi(_mm_subs_epu8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_subs_epu16"); pi(_mm_subs_epu16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mullo_epi16"); pi(_mm_mullo_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mulhi_epi16"); pi(_mm_mulhi_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mulhi_epu16"); pi(_mm_mulhi_epu16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mul_epu32"); pi(_mm_mul_epu32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_madd_epi16"); pi(_mm_madd_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sad_epu8"); pi(_mm_sad_epu8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_avg_epu8"); pi(_mm_avg_epu8(vi(k), vi(j))); }
}
static void t7(void) {
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_avg_epu16"); pi(_mm_avg_epu16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_epu8"); pi(_mm_min_epu8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_epu8"); pi(_mm_max_epu8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_epi16"); pi(_mm_min_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_epi16"); pi(_mm_max_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_and_si128"); pi(_mm_and_si128(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_or_si128"); pi(_mm_or_si128(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_xor_si128"); pi(_mm_xor_si128(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_andnot_si128"); pi(_mm_andnot_si128(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpeq_epi8"); pi(_mm_cmpeq_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpeq_epi16"); pi(_mm_cmpeq_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpeq_epi32"); pi(_mm_cmpeq_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpgt_epi8"); pi(_mm_cmpgt_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpgt_epi16"); pi(_mm_cmpgt_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpgt_epi32"); pi(_mm_cmpgt_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmplt_epi8"); pi(_mm_cmplt_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmplt_epi16"); pi(_mm_cmplt_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmplt_epi32"); pi(_mm_cmplt_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) { printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 0));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 1));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 3));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 7));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 8));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 15));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 16));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 31));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 33));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 64));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), 65));printf("mm_slli_epi16"); pi(_mm_slli_epi16(vi(k), k * 5)); }
	for (int k = 0; k < N; k++) { printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 0));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 1));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 3));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 7));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 8));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 15));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 16));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 31));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 33));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 64));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), 65));printf("mm_slli_epi32"); pi(_mm_slli_epi32(vi(k), k * 5)); }
	for (int k = 0; k < N; k++) { printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 0));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 1));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 3));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 7));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 8));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 15));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 16));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 31));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 33));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 64));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), 65));printf("mm_slli_epi64"); pi(_mm_slli_epi64(vi(k), k * 5)); }
	for (int k = 0; k < N; k++) { printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 0));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 1));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 3));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 7));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 8));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 15));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 16));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 31));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 33));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 64));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), 65));printf("mm_srli_epi16"); pi(_mm_srli_epi16(vi(k), k * 5)); }
	for (int k = 0; k < N; k++) { printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 0));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 1));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 3));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 7));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 8));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 15));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 16));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 31));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 33));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 64));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), 65));printf("mm_srli_epi32"); pi(_mm_srli_epi32(vi(k), k * 5)); }
	for (int k = 0; k < N; k++) { printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 0));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 1));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 3));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 7));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 8));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 15));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 16));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 31));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 33));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 64));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), 65));printf("mm_srli_epi64"); pi(_mm_srli_epi64(vi(k), k * 5)); }
	for (int k = 0; k < N; k++) { printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 0));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 1));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 3));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 7));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 8));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 15));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 16));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 31));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 33));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 64));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), 65));printf("mm_srai_epi16"); pi(_mm_srai_epi16(vi(k), k * 5)); }
}
static void t8(void) {
	for (int k = 0; k < N; k++) { printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 0));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 1));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 3));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 7));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 8));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 15));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 16));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 31));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 33));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 64));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), 65));printf("mm_srai_epi32"); pi(_mm_srai_epi32(vi(k), k * 5)); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sll_epi16"); pi(_mm_sll_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sll_epi32"); pi(_mm_sll_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sll_epi64"); pi(_mm_sll_epi64(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_srl_epi16"); pi(_mm_srl_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_srl_epi32"); pi(_mm_srl_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_srl_epi64"); pi(_mm_srl_epi64(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sra_epi16"); pi(_mm_sra_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sra_epi32"); pi(_mm_sra_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_packs_epi16"); pi(_mm_packs_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_packs_epi32"); pi(_mm_packs_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_packus_epi16"); pi(_mm_packus_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpacklo_epi8"); pi(_mm_unpacklo_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpacklo_epi16"); pi(_mm_unpacklo_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpacklo_epi32"); pi(_mm_unpacklo_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpacklo_epi64"); pi(_mm_unpacklo_epi64(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpackhi_epi8"); pi(_mm_unpackhi_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpackhi_epi16"); pi(_mm_unpackhi_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpackhi_epi32"); pi(_mm_unpackhi_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_unpackhi_epi64"); pi(_mm_unpackhi_epi64(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) { printf("mm_shuffle_epi32"); pi(_mm_shuffle_epi32(vi((k + 0) % N), 0));printf("mm_shuffle_epi32"); pi(_mm_shuffle_epi32(vi((k + 0) % N), 1));printf("mm_shuffle_epi32"); pi(_mm_shuffle_epi32(vi((k + 0) % N), 2));printf("mm_shuffle_epi32"); pi(_mm_shuffle_epi32(vi((k + 0) % N), 3));printf("mm_shuffle_epi32"); pi(_mm_shuffle_epi32(vi((k + 0) % N), 27));printf("mm_shuffle_epi32"); pi(_mm_shuffle_epi32(vi((k + 0) % N), 78));printf("mm_shuffle_epi32"); pi(_mm_shuffle_epi32(vi((k + 0) % N), 147));printf("mm_shuffle_epi32"); pi(_mm_shuffle_epi32(vi((k + 0) % N), 228));printf("mm_shuffle_epi32"); pi(_mm_shuffle_epi32(vi((k + 0) % N), 255)); }
	for (int k = 0; k < N; k++) { printf("mm_shufflelo_epi16"); pi(_mm_shufflelo_epi16(vi((k + 0) % N), 0));printf("mm_shufflelo_epi16"); pi(_mm_shufflelo_epi16(vi((k + 0) % N), 1));printf("mm_shufflelo_epi16"); pi(_mm_shufflelo_epi16(vi((k + 0) % N), 2));printf("mm_shufflelo_epi16"); pi(_mm_shufflelo_epi16(vi((k + 0) % N), 3));printf("mm_shufflelo_epi16"); pi(_mm_shufflelo_epi16(vi((k + 0) % N), 27));printf("mm_shufflelo_epi16"); pi(_mm_shufflelo_epi16(vi((k + 0) % N), 78));printf("mm_shufflelo_epi16"); pi(_mm_shufflelo_epi16(vi((k + 0) % N), 147));printf("mm_shufflelo_epi16"); pi(_mm_shufflelo_epi16(vi((k + 0) % N), 228));printf("mm_shufflelo_epi16"); pi(_mm_shufflelo_epi16(vi((k + 0) % N), 255)); }
	for (int k = 0; k < N; k++) { printf("mm_shufflehi_epi16"); pi(_mm_shufflehi_epi16(vi((k + 0) % N), 0));printf("mm_shufflehi_epi16"); pi(_mm_shufflehi_epi16(vi((k + 0) % N), 1));printf("mm_shufflehi_epi16"); pi(_mm_shufflehi_epi16(vi((k + 0) % N), 2));printf("mm_shufflehi_epi16"); pi(_mm_shufflehi_epi16(vi((k + 0) % N), 3));printf("mm_shufflehi_epi16"); pi(_mm_shufflehi_epi16(vi((k + 0) % N), 27));printf("mm_shufflehi_epi16"); pi(_mm_shufflehi_epi16(vi((k + 0) % N), 78));printf("mm_shufflehi_epi16"); pi(_mm_shufflehi_epi16(vi((k + 0) % N), 147));printf("mm_shufflehi_epi16"); pi(_mm_shufflehi_epi16(vi((k + 0) % N), 228));printf("mm_shufflehi_epi16"); pi(_mm_shufflehi_epi16(vi((k + 0) % N), 255)); }
	for (int k = 0; k < N; k++) { printf("mm_movemask_epi8"); pn(_mm_movemask_epi8(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_extract_epi16"); pn(_mm_extract_epi16(vi((k + 0) % N), 0));printf("mm_extract_epi16"); pn(_mm_extract_epi16(vi((k + 0) % N), 1));printf("mm_extract_epi16"); pn(_mm_extract_epi16(vi((k + 0) % N), 2));printf("mm_extract_epi16"); pn(_mm_extract_epi16(vi((k + 0) % N), 3));printf("mm_extract_epi16"); pn(_mm_extract_epi16(vi((k + 0) % N), 5));printf("mm_extract_epi16"); pn(_mm_extract_epi16(vi((k + 0) % N), 7)); }
}
static void t9(void) {
	for (int k = 0; k < N; k++) { printf("mm_insert_epi16"); pi(_mm_insert_epi16(vi((k + 0) % N), fi((k + 3) % N), 0));printf("mm_insert_epi16"); pi(_mm_insert_epi16(vi((k + 0) % N), fi((k + 3) % N), 1));printf("mm_insert_epi16"); pi(_mm_insert_epi16(vi((k + 0) % N), fi((k + 3) % N), 2));printf("mm_insert_epi16"); pi(_mm_insert_epi16(vi((k + 0) % N), fi((k + 3) % N), 3));printf("mm_insert_epi16"); pi(_mm_insert_epi16(vi((k + 0) % N), fi((k + 3) % N), 5));printf("mm_insert_epi16"); pi(_mm_insert_epi16(vi((k + 0) % N), fi((k + 3) % N), 7)); }
	for (int k = 0; k < N; k++) { printf("mm_setzero_si128"); pi(_mm_setzero_si128()); }
	for (int k = 0; k < N; k++) { printf("mm_set1_epi8"); pi(_mm_set1_epi8(fi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_set1_epi16"); pi(_mm_set1_epi16(fi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_set1_epi32"); pi(_mm_set1_epi32(fi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_set1_epi64x"); pi(_mm_set1_epi64x(fl((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_set_epi64x"); pi(_mm_set_epi64x(fl(k), fl(j))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtsi32_si128"); pi(_mm_cvtsi32_si128(fi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtsi64_si128"); pi(_mm_cvtsi64_si128(fl((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtsi128_si32"); pn(_mm_cvtsi128_si32(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtsi128_si64"); pn(_mm_cvtsi128_si64(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_move_epi64"); pi(_mm_move_epi64(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_addsub_ps"); ps(_mm_addsub_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_addsub_pd"); pd(_mm_addsub_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hadd_ps"); ps(_mm_hadd_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hadd_pd"); pd(_mm_hadd_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hsub_ps"); ps(_mm_hsub_ps(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hsub_pd"); pd(_mm_hsub_pd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) { printf("mm_movehdup_ps"); ps(_mm_movehdup_ps(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_moveldup_ps"); ps(_mm_moveldup_ps(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_movedup_pd"); pd(_mm_movedup_pd(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_abs_epi8"); pi(_mm_abs_epi8(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_abs_epi16"); pi(_mm_abs_epi16(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_abs_epi32"); pi(_mm_abs_epi32(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_shuffle_epi8"); pi(_mm_shuffle_epi8(vi(k), vi(j))); }
}
static void t10(void) {
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_maddubs_epi16"); pi(_mm_maddubs_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mulhrs_epi16"); pi(_mm_mulhrs_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sign_epi8"); pi(_mm_sign_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sign_epi16"); pi(_mm_sign_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_sign_epi32"); pi(_mm_sign_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hadd_epi16"); pi(_mm_hadd_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hadd_epi32"); pi(_mm_hadd_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hadds_epi16"); pi(_mm_hadds_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hsub_epi16"); pi(_mm_hsub_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hsub_epi32"); pi(_mm_hsub_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_hsubs_epi16"); pi(_mm_hsubs_epi16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) { printf("mm_blend_ps"); ps(_mm_blend_ps(vs((k + 0) % N), vs((k + 3) % N), 0));printf("mm_blend_ps"); ps(_mm_blend_ps(vs((k + 0) % N), vs((k + 3) % N), 1));printf("mm_blend_ps"); ps(_mm_blend_ps(vs((k + 0) % N), vs((k + 3) % N), 2));printf("mm_blend_ps"); ps(_mm_blend_ps(vs((k + 0) % N), vs((k + 3) % N), 5));printf("mm_blend_ps"); ps(_mm_blend_ps(vs((k + 0) % N), vs((k + 3) % N), 10));printf("mm_blend_ps"); ps(_mm_blend_ps(vs((k + 0) % N), vs((k + 3) % N), 15)); }
	for (int k = 0; k < N; k++) { printf("mm_blend_pd"); pd(_mm_blend_pd(vd((k + 0) % N), vd((k + 3) % N), 0));printf("mm_blend_pd"); pd(_mm_blend_pd(vd((k + 0) % N), vd((k + 3) % N), 1));printf("mm_blend_pd"); pd(_mm_blend_pd(vd((k + 0) % N), vd((k + 3) % N), 2));printf("mm_blend_pd"); pd(_mm_blend_pd(vd((k + 0) % N), vd((k + 3) % N), 3)); }
	for (int k = 0; k < N; k++) { printf("mm_blend_epi16"); pi(_mm_blend_epi16(vi((k + 0) % N), vi((k + 3) % N), 0));printf("mm_blend_epi16"); pi(_mm_blend_epi16(vi((k + 0) % N), vi((k + 3) % N), 1));printf("mm_blend_epi16"); pi(_mm_blend_epi16(vi((k + 0) % N), vi((k + 3) % N), 2));printf("mm_blend_epi16"); pi(_mm_blend_epi16(vi((k + 0) % N), vi((k + 3) % N), 3));printf("mm_blend_epi16"); pi(_mm_blend_epi16(vi((k + 0) % N), vi((k + 3) % N), 27));printf("mm_blend_epi16"); pi(_mm_blend_epi16(vi((k + 0) % N), vi((k + 3) % N), 78));printf("mm_blend_epi16"); pi(_mm_blend_epi16(vi((k + 0) % N), vi((k + 3) % N), 147));printf("mm_blend_epi16"); pi(_mm_blend_epi16(vi((k + 0) % N), vi((k + 3) % N), 228));printf("mm_blend_epi16"); pi(_mm_blend_epi16(vi((k + 0) % N), vi((k + 3) % N), 255)); }
	for (int k = 0; k < N; k++) { printf("mm_blendv_ps"); ps(_mm_blendv_ps(vs((k + 0) % N), vs((k + 3) % N), vs((k + 6) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_blendv_pd"); pd(_mm_blendv_pd(vd((k + 0) % N), vd((k + 3) % N), vd((k + 6) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_blendv_epi8"); pi(_mm_blendv_epi8(vi((k + 0) % N), vi((k + 3) % N), vi((k + 6) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_dp_ps"); ps(_mm_dp_ps(vs((k + 0) % N), vs((k + 3) % N), 113));printf("mm_dp_ps"); ps(_mm_dp_ps(vs((k + 0) % N), vs((k + 3) % N), 255));printf("mm_dp_ps"); ps(_mm_dp_ps(vs((k + 0) % N), vs((k + 3) % N), 127));printf("mm_dp_ps"); ps(_mm_dp_ps(vs((k + 0) % N), vs((k + 3) % N), 20)); }
	for (int k = 0; k < N; k++) { printf("mm_dp_pd"); pd(_mm_dp_pd(vd((k + 0) % N), vd((k + 3) % N), 49));printf("mm_dp_pd"); pd(_mm_dp_pd(vd((k + 0) % N), vd((k + 3) % N), 18));printf("mm_dp_pd"); pd(_mm_dp_pd(vd((k + 0) % N), vd((k + 3) % N), 51));printf("mm_dp_pd"); pd(_mm_dp_pd(vd((k + 0) % N), vd((k + 3) % N), 255)); }
	for (int k = 0; k < N; k++) { printf("mm_insert_ps"); ps(_mm_insert_ps(vs((k + 0) % N), vs((k + 3) % N), 0));printf("mm_insert_ps"); ps(_mm_insert_ps(vs((k + 0) % N), vs((k + 3) % N), 1));printf("mm_insert_ps"); ps(_mm_insert_ps(vs((k + 0) % N), vs((k + 3) % N), 2));printf("mm_insert_ps"); ps(_mm_insert_ps(vs((k + 0) % N), vs((k + 3) % N), 3));printf("mm_insert_ps"); ps(_mm_insert_ps(vs((k + 0) % N), vs((k + 3) % N), 27));printf("mm_insert_ps"); ps(_mm_insert_ps(vs((k + 0) % N), vs((k + 3) % N), 78));printf("mm_insert_ps"); ps(_mm_insert_ps(vs((k + 0) % N), vs((k + 3) % N), 147));printf("mm_insert_ps"); ps(_mm_insert_ps(vs((k + 0) % N), vs((k + 3) % N), 228));printf("mm_insert_ps"); ps(_mm_insert_ps(vs((k + 0) % N), vs((k + 3) % N), 255)); }
	for (int k = 0; k < N; k++) { printf("mm_extract_ps"); pn(_mm_extract_ps(vs((k + 0) % N), 0));printf("mm_extract_ps"); pn(_mm_extract_ps(vs((k + 0) % N), 1));printf("mm_extract_ps"); pn(_mm_extract_ps(vs((k + 0) % N), 2));printf("mm_extract_ps"); pn(_mm_extract_ps(vs((k + 0) % N), 3)); }
	for (int k = 0; k < N; k++) { printf("mm_extract_epi8"); pn(_mm_extract_epi8(vi((k + 0) % N), 0));printf("mm_extract_epi8"); pn(_mm_extract_epi8(vi((k + 0) % N), 1));printf("mm_extract_epi8"); pn(_mm_extract_epi8(vi((k + 0) % N), 2));printf("mm_extract_epi8"); pn(_mm_extract_epi8(vi((k + 0) % N), 3));printf("mm_extract_epi8"); pn(_mm_extract_epi8(vi((k + 0) % N), 5));printf("mm_extract_epi8"); pn(_mm_extract_epi8(vi((k + 0) % N), 7));printf("mm_extract_epi8"); pn(_mm_extract_epi8(vi((k + 0) % N), 12));printf("mm_extract_epi8"); pn(_mm_extract_epi8(vi((k + 0) % N), 15)); }
	for (int k = 0; k < N; k++) { printf("mm_extract_epi32"); pn(_mm_extract_epi32(vi((k + 0) % N), 0));printf("mm_extract_epi32"); pn(_mm_extract_epi32(vi((k + 0) % N), 1));printf("mm_extract_epi32"); pn(_mm_extract_epi32(vi((k + 0) % N), 2));printf("mm_extract_epi32"); pn(_mm_extract_epi32(vi((k + 0) % N), 3)); }
	for (int k = 0; k < N; k++) { printf("mm_extract_epi64"); pn(_mm_extract_epi64(vi((k + 0) % N), 0));printf("mm_extract_epi64"); pn(_mm_extract_epi64(vi((k + 0) % N), 1)); }
	for (int k = 0; k < N; k++) { printf("mm_insert_epi8"); pi(_mm_insert_epi8(vi((k + 0) % N), fi((k + 3) % N), 0));printf("mm_insert_epi8"); pi(_mm_insert_epi8(vi((k + 0) % N), fi((k + 3) % N), 1));printf("mm_insert_epi8"); pi(_mm_insert_epi8(vi((k + 0) % N), fi((k + 3) % N), 2));printf("mm_insert_epi8"); pi(_mm_insert_epi8(vi((k + 0) % N), fi((k + 3) % N), 3));printf("mm_insert_epi8"); pi(_mm_insert_epi8(vi((k + 0) % N), fi((k + 3) % N), 5));printf("mm_insert_epi8"); pi(_mm_insert_epi8(vi((k + 0) % N), fi((k + 3) % N), 7));printf("mm_insert_epi8"); pi(_mm_insert_epi8(vi((k + 0) % N), fi((k + 3) % N), 12));printf("mm_insert_epi8"); pi(_mm_insert_epi8(vi((k + 0) % N), fi((k + 3) % N), 15)); }
}
static void t11(void) {
	for (int k = 0; k < N; k++) { printf("mm_insert_epi32"); pi(_mm_insert_epi32(vi((k + 0) % N), fi((k + 3) % N), 0));printf("mm_insert_epi32"); pi(_mm_insert_epi32(vi((k + 0) % N), fi((k + 3) % N), 1));printf("mm_insert_epi32"); pi(_mm_insert_epi32(vi((k + 0) % N), fi((k + 3) % N), 2));printf("mm_insert_epi32"); pi(_mm_insert_epi32(vi((k + 0) % N), fi((k + 3) % N), 3)); }
	for (int k = 0; k < N; k++) { printf("mm_insert_epi64"); pi(_mm_insert_epi64(vi((k + 0) % N), fl((k + 3) % N), 0));printf("mm_insert_epi64"); pi(_mm_insert_epi64(vi((k + 0) % N), fl((k + 3) % N), 1)); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpeq_epi64"); pi(_mm_cmpeq_epi64(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_epi8"); pi(_mm_max_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_epi8"); pi(_mm_min_epi8(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_epu16"); pi(_mm_max_epu16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_epu16"); pi(_mm_min_epu16(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_epi32"); pi(_mm_max_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_epi32"); pi(_mm_min_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_max_epu32"); pi(_mm_max_epu32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_min_epu32"); pi(_mm_min_epu32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mullo_epi32"); pi(_mm_mullo_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_mul_epi32"); pi(_mm_mul_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_packus_epi32"); pi(_mm_packus_epi32(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) { printf("mm_minpos_epu16"); pi(_mm_minpos_epu16(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_mpsadbw_epu8"); pi(_mm_mpsadbw_epu8(vi((k + 0) % N), vi((k + 3) % N), 0));printf("mm_mpsadbw_epu8"); pi(_mm_mpsadbw_epu8(vi((k + 0) % N), vi((k + 3) % N), 1));printf("mm_mpsadbw_epu8"); pi(_mm_mpsadbw_epu8(vi((k + 0) % N), vi((k + 3) % N), 2));printf("mm_mpsadbw_epu8"); pi(_mm_mpsadbw_epu8(vi((k + 0) % N), vi((k + 3) % N), 3));printf("mm_mpsadbw_epu8"); pi(_mm_mpsadbw_epu8(vi((k + 0) % N), vi((k + 3) % N), 4));printf("mm_mpsadbw_epu8"); pi(_mm_mpsadbw_epu8(vi((k + 0) % N), vi((k + 3) % N), 5));printf("mm_mpsadbw_epu8"); pi(_mm_mpsadbw_epu8(vi((k + 0) % N), vi((k + 3) % N), 6));printf("mm_mpsadbw_epu8"); pi(_mm_mpsadbw_epu8(vi((k + 0) % N), vi((k + 3) % N), 7)); }
	for (int k = 0; k < N; k++) { printf("mm_round_ps"); ps(_mm_round_ps(vs((k + 0) % N), 0));printf("mm_round_ps"); ps(_mm_round_ps(vs((k + 0) % N), 1));printf("mm_round_ps"); ps(_mm_round_ps(vs((k + 0) % N), 2));printf("mm_round_ps"); ps(_mm_round_ps(vs((k + 0) % N), 3));printf("mm_round_ps"); ps(_mm_round_ps(vs((k + 0) % N), 4));printf("mm_round_ps"); ps(_mm_round_ps(vs((k + 0) % N), 8));printf("mm_round_ps"); ps(_mm_round_ps(vs((k + 0) % N), 9));printf("mm_round_ps"); ps(_mm_round_ps(vs((k + 0) % N), 10));printf("mm_round_ps"); ps(_mm_round_ps(vs((k + 0) % N), 11)); }
	for (int k = 0; k < N; k++) { printf("mm_round_pd"); pd(_mm_round_pd(vd((k + 0) % N), 0));printf("mm_round_pd"); pd(_mm_round_pd(vd((k + 0) % N), 1));printf("mm_round_pd"); pd(_mm_round_pd(vd((k + 0) % N), 2));printf("mm_round_pd"); pd(_mm_round_pd(vd((k + 0) % N), 3));printf("mm_round_pd"); pd(_mm_round_pd(vd((k + 0) % N), 4));printf("mm_round_pd"); pd(_mm_round_pd(vd((k + 0) % N), 8));printf("mm_round_pd"); pd(_mm_round_pd(vd((k + 0) % N), 9));printf("mm_round_pd"); pd(_mm_round_pd(vd((k + 0) % N), 10));printf("mm_round_pd"); pd(_mm_round_pd(vd((k + 0) % N), 11)); }
	for (int k = 0; k < N; k++) { printf("mm_round_ss"); ps(_mm_round_ss(vs((k + 0) % N), vs((k + 3) % N), 0));printf("mm_round_ss"); ps(_mm_round_ss(vs((k + 0) % N), vs((k + 3) % N), 1));printf("mm_round_ss"); ps(_mm_round_ss(vs((k + 0) % N), vs((k + 3) % N), 2));printf("mm_round_ss"); ps(_mm_round_ss(vs((k + 0) % N), vs((k + 3) % N), 3));printf("mm_round_ss"); ps(_mm_round_ss(vs((k + 0) % N), vs((k + 3) % N), 4));printf("mm_round_ss"); ps(_mm_round_ss(vs((k + 0) % N), vs((k + 3) % N), 8));printf("mm_round_ss"); ps(_mm_round_ss(vs((k + 0) % N), vs((k + 3) % N), 9));printf("mm_round_ss"); ps(_mm_round_ss(vs((k + 0) % N), vs((k + 3) % N), 10));printf("mm_round_ss"); ps(_mm_round_ss(vs((k + 0) % N), vs((k + 3) % N), 11)); }
	for (int k = 0; k < N; k++) { printf("mm_round_sd"); pd(_mm_round_sd(vd((k + 0) % N), vd((k + 3) % N), 0));printf("mm_round_sd"); pd(_mm_round_sd(vd((k + 0) % N), vd((k + 3) % N), 1));printf("mm_round_sd"); pd(_mm_round_sd(vd((k + 0) % N), vd((k + 3) % N), 2));printf("mm_round_sd"); pd(_mm_round_sd(vd((k + 0) % N), vd((k + 3) % N), 3));printf("mm_round_sd"); pd(_mm_round_sd(vd((k + 0) % N), vd((k + 3) % N), 4));printf("mm_round_sd"); pd(_mm_round_sd(vd((k + 0) % N), vd((k + 3) % N), 8));printf("mm_round_sd"); pd(_mm_round_sd(vd((k + 0) % N), vd((k + 3) % N), 9));printf("mm_round_sd"); pd(_mm_round_sd(vd((k + 0) % N), vd((k + 3) % N), 10));printf("mm_round_sd"); pd(_mm_round_sd(vd((k + 0) % N), vd((k + 3) % N), 11)); }
	for (int k = 0; k < N; k++) { printf("mm_floor_ps"); ps(_mm_floor_ps(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_ceil_ps"); ps(_mm_ceil_ps(vs((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_floor_pd"); pd(_mm_floor_pd(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_ceil_pd"); pd(_mm_ceil_pd(vd((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_floor_ss"); ps(_mm_floor_ss(vs(k), vs(j))); }
}
static void t12(void) {
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_ceil_ss"); ps(_mm_ceil_ss(vs(k), vs(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_floor_sd"); pd(_mm_floor_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_ceil_sd"); pd(_mm_ceil_sd(vd(k), vd(j))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepi8_epi16"); pi(_mm_cvtepi8_epi16(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepi8_epi32"); pi(_mm_cvtepi8_epi32(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepi8_epi64"); pi(_mm_cvtepi8_epi64(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepi16_epi32"); pi(_mm_cvtepi16_epi32(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepi16_epi64"); pi(_mm_cvtepi16_epi64(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepi32_epi64"); pi(_mm_cvtepi32_epi64(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepu8_epi16"); pi(_mm_cvtepu8_epi16(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepu8_epi32"); pi(_mm_cvtepu8_epi32(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepu8_epi64"); pi(_mm_cvtepu8_epi64(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepu16_epi32"); pi(_mm_cvtepu16_epi32(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepu16_epi64"); pi(_mm_cvtepu16_epi64(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_cvtepu32_epi64"); pi(_mm_cvtepu32_epi64(vi((k + 0) % N))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_testz_si128"); pn(_mm_testz_si128(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_testc_si128"); pn(_mm_testc_si128(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_testnzc_si128"); pn(_mm_testnzc_si128(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_cmpgt_epi64"); pi(_mm_cmpgt_epi64(vi(k), vi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_crc32_u8"); pn(_mm_crc32_u8(fi(k), fi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_crc32_u16"); pn(_mm_crc32_u16(fi(k), fi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_crc32_u32"); pn(_mm_crc32_u32(fi(k), fi(j))); }
	for (int k = 0; k < N; k++) for (int j = 0; j < N; j++) { printf("mm_crc32_u64"); pn(_mm_crc32_u64(fl(k), fl(j))); }
	for (int k = 0; k < N; k++) { printf("mm_popcnt_u32"); pn(_mm_popcnt_u32(fi((k + 0) % N))); }
	for (int k = 0; k < N; k++) { printf("mm_popcnt_u64"); pn(_mm_popcnt_u64(fl((k + 0) % N))); }
}
static void t13(void) {
	for (int k = 0; k < N; k++) { printf("mm_slli_si128"); pi(_mm_slli_si128(vi(k), 0)); printf("mm_srli_si128"); pi(_mm_srli_si128(vi(k), 0)); printf("mm_alignr_epi8"); pi(_mm_alignr_epi8(vi(k), vi((k + 1) % N), 0)); }
	for (int k = 0; k < N; k++) { printf("mm_slli_si128"); pi(_mm_slli_si128(vi(k), 1)); printf("mm_srli_si128"); pi(_mm_srli_si128(vi(k), 1)); printf("mm_alignr_epi8"); pi(_mm_alignr_epi8(vi(k), vi((k + 1) % N), 1)); }
	for (int k = 0; k < N; k++) { printf("mm_slli_si128"); pi(_mm_slli_si128(vi(k), 5)); printf("mm_srli_si128"); pi(_mm_srli_si128(vi(k), 5)); printf("mm_alignr_epi8"); pi(_mm_alignr_epi8(vi(k), vi((k + 1) % N), 5)); }
	for (int k = 0; k < N; k++) { printf("mm_slli_si128"); pi(_mm_slli_si128(vi(k), 8)); printf("mm_srli_si128"); pi(_mm_srli_si128(vi(k), 8)); printf("mm_alignr_epi8"); pi(_mm_alignr_epi8(vi(k), vi((k + 1) % N), 8)); }
	for (int k = 0; k < N; k++) { printf("mm_slli_si128"); pi(_mm_slli_si128(vi(k), 12)); printf("mm_srli_si128"); pi(_mm_srli_si128(vi(k), 12)); printf("mm_alignr_epi8"); pi(_mm_alignr_epi8(vi(k), vi((k + 1) % N), 12)); }
	for (int k = 0; k < N; k++) { printf("mm_slli_si128"); pi(_mm_slli_si128(vi(k), 15)); printf("mm_srli_si128"); pi(_mm_srli_si128(vi(k), 15)); printf("mm_alignr_epi8"); pi(_mm_alignr_epi8(vi(k), vi((k + 1) % N), 15)); }
	for (int k = 0; k < N; k++) { printf("mm_slli_si128"); pi(_mm_slli_si128(vi(k), 16)); printf("mm_srli_si128"); pi(_mm_srli_si128(vi(k), 16)); printf("mm_alignr_epi8"); pi(_mm_alignr_epi8(vi(k), vi((k + 1) % N), 16)); }
	for (int k = 0; k < N; k++) { printf("mm_slli_si128"); pi(_mm_slli_si128(vi(k), 31)); printf("mm_srli_si128"); pi(_mm_srli_si128(vi(k), 31)); printf("mm_alignr_epi8"); pi(_mm_alignr_epi8(vi(k), vi((k + 1) % N), 31)); }
	pi(_mm_set_epi8(1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,-16)); pi(_mm_setr_epi8(1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,-16)); pi(_mm_set_epi16(1,-2,3,4,5,6,7,8)); pi(_mm_setr_epi16(1,-2,3,4,5,6,7,8)); pi(_mm_set_epi32(1,-2,3,4)); pi(_mm_setr_epi32(1,-2,3,4));
}
int main(void) {
	t0();
	t1();
	t2();
	t3();
	t4();
	t5();
	t6();
	t7();
	t8();
	t9();
	t10();
	t11();
	t12();
	t13();
	return 0;
}
