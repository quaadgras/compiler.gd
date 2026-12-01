// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

// The headers of x86's intrinsics, up to SSE4.2 (vector.go). A function
// that has no body here is internal/c23/simd's.

var simdHeaders = map[string]string{
	"xmmintrin.h": `#ifndef _XMMINTRIN_H
#define _XMMINTRIN_H
#include <stdlib.h>
typedef float __m128 __attribute__((__vector_size__(16), __may_alias__));
typedef float __m128_u __attribute__((__vector_size__(16), __may_alias__, __aligned__(1)));
typedef float __v4sf __attribute__((__vector_size__(16)));
#define _MM_SHUFFLE(a, b, c, d) (((a) << 6) | ((b) << 4) | ((c) << 2) | (d))
#define _MM_HINT_T0 3
#define _MM_HINT_T1 2
#define _MM_HINT_T2 1
#define _MM_HINT_NTA 0
#define _MM_EXCEPT_MASK 0x003f
#define _MM_MASK_MASK 0x1f80
#define _MM_ROUND_MASK 0x6000
#define _MM_ROUND_NEAREST 0x0000
#define _MM_ROUND_DOWN 0x2000
#define _MM_ROUND_UP 0x4000
#define _MM_ROUND_TOWARD_ZERO 0x6000
#define _MM_FLUSH_ZERO_MASK 0x8000
#define _MM_FLUSH_ZERO_ON 0x8000
#define _MM_FLUSH_ZERO_OFF 0x0000
__m128 _mm_add_ps(__m128 a, __m128 b);
__m128 _mm_sub_ps(__m128 a, __m128 b);
__m128 _mm_mul_ps(__m128 a, __m128 b);
__m128 _mm_div_ps(__m128 a, __m128 b);
__m128 _mm_min_ps(__m128 a, __m128 b);
__m128 _mm_max_ps(__m128 a, __m128 b);
__m128 _mm_sqrt_ps(__m128 a);
__m128 _mm_rcp_ps(__m128 a);
__m128 _mm_rsqrt_ps(__m128 a);
__m128 _mm_add_ss(__m128 a, __m128 b);
__m128 _mm_sub_ss(__m128 a, __m128 b);
__m128 _mm_mul_ss(__m128 a, __m128 b);
__m128 _mm_div_ss(__m128 a, __m128 b);
__m128 _mm_min_ss(__m128 a, __m128 b);
__m128 _mm_max_ss(__m128 a, __m128 b);
__m128 _mm_sqrt_ss(__m128 a);
__m128 _mm_rcp_ss(__m128 a);
__m128 _mm_rsqrt_ss(__m128 a);
__m128 _mm_and_ps(__m128 a, __m128 b);
__m128 _mm_or_ps(__m128 a, __m128 b);
__m128 _mm_xor_ps(__m128 a, __m128 b);
__m128 _mm_andnot_ps(__m128 a, __m128 b);
__m128 _mm_cmpeq_ps(__m128 a, __m128 b);
__m128 _mm_cmplt_ps(__m128 a, __m128 b);
__m128 _mm_cmple_ps(__m128 a, __m128 b);
__m128 _mm_cmpgt_ps(__m128 a, __m128 b);
__m128 _mm_cmpge_ps(__m128 a, __m128 b);
__m128 _mm_cmpneq_ps(__m128 a, __m128 b);
__m128 _mm_cmpnlt_ps(__m128 a, __m128 b);
__m128 _mm_cmpnle_ps(__m128 a, __m128 b);
__m128 _mm_cmpngt_ps(__m128 a, __m128 b);
__m128 _mm_cmpnge_ps(__m128 a, __m128 b);
__m128 _mm_cmpunord_ps(__m128 a, __m128 b);
__m128 _mm_cmpord_ps(__m128 a, __m128 b);
__m128 _mm_cmpeq_ss(__m128 a, __m128 b);
__m128 _mm_cmplt_ss(__m128 a, __m128 b);
__m128 _mm_cmple_ss(__m128 a, __m128 b);
__m128 _mm_cmpgt_ss(__m128 a, __m128 b);
__m128 _mm_cmpge_ss(__m128 a, __m128 b);
__m128 _mm_cmpneq_ss(__m128 a, __m128 b);
__m128 _mm_cmpnlt_ss(__m128 a, __m128 b);
__m128 _mm_cmpnle_ss(__m128 a, __m128 b);
__m128 _mm_cmpngt_ss(__m128 a, __m128 b);
__m128 _mm_cmpnge_ss(__m128 a, __m128 b);
__m128 _mm_cmpunord_ss(__m128 a, __m128 b);
__m128 _mm_cmpord_ss(__m128 a, __m128 b);
int _mm_comieq_ss(__m128 a, __m128 b);
int _mm_comineq_ss(__m128 a, __m128 b);
int _mm_comilt_ss(__m128 a, __m128 b);
int _mm_comile_ss(__m128 a, __m128 b);
int _mm_comigt_ss(__m128 a, __m128 b);
int _mm_comige_ss(__m128 a, __m128 b);
__m128 _mm_unpacklo_ps(__m128 a, __m128 b);
__m128 _mm_unpackhi_ps(__m128 a, __m128 b);
__m128 _mm_movelh_ps(__m128 a, __m128 b);
__m128 _mm_movehl_ps(__m128 a, __m128 b);
__m128 _mm_move_ss(__m128 a, __m128 b);
__m128 _mm_shuffle_ps(__m128 a, __m128 b, unsigned char m);
int _mm_movemask_ps(__m128 a);
__m128 _mm_setzero_ps(void);
__m128 _mm_set_ss(float e);
__m128 _mm_set1_ps(float e);
__m128 _mm_set_ps(float d, float c, float b, float a);
__m128 _mm_setr_ps(float a, float b, float c, float d);
float _mm_cvtss_f32(__m128 a);
int _mm_cvtss_si32(__m128 a);
int _mm_cvttss_si32(__m128 a);
long long _mm_cvttss_si64(__m128 a);
long long _mm_cvtss_si64(__m128 a);
__m128 _mm_cvtsi32_ss(__m128 a, int b);
__m128 _mm_cvtsi64_ss(__m128 a, long long b);
#define _mm_prefetch(p, h) ((void)(p))
static __inline void _mm_pause(void) { }
static __inline void _mm_sfence(void) { __cc_atomic_fence(); }
/* The control register is Go's: rounding to nearest, no exception unmasked. */
static __inline unsigned int _mm_getcsr(void) { return 0x1f80; }
static __inline void _mm_setcsr(unsigned int __c) { (void)__c; }
#define _MM_SET_ROUNDING_MODE(m) _mm_setcsr(m)
#define _MM_GET_ROUNDING_MODE() (_mm_getcsr() & _MM_ROUND_MASK)
#define _MM_SET_FLUSH_ZERO_MODE(m) _mm_setcsr(m)
#define _MM_GET_FLUSH_ZERO_MODE() (_mm_getcsr() & _MM_FLUSH_ZERO_MASK)
static __inline void *_mm_malloc(size_t __n, size_t __a) { return __a <= 16 ? malloc(__n) : aligned_alloc(__a, (__n + __a - 1) / __a * __a); }
static __inline void _mm_free(void *__p) { free(__p); }
#define _mm_set_ps1(e) _mm_set1_ps(e)
#define _mm_undefined_ps() _mm_setzero_ps()
#define _mm_cvt_ss2si(a) _mm_cvtss_si32(a)
#define _mm_cvtt_ss2si(a) _mm_cvttss_si32(a)
#define _mm_cvt_si2ss(a, b) _mm_cvtsi32_ss(a, b)
#define _mm_ucomieq_ss _mm_comieq_ss
#define _mm_ucomineq_ss _mm_comineq_ss
#define _mm_ucomilt_ss _mm_comilt_ss
#define _mm_ucomile_ss _mm_comile_ss
#define _mm_ucomigt_ss _mm_comigt_ss
#define _mm_ucomige_ss _mm_comige_ss
static __inline __m128 _mm_load_ps(const float *__p) { return *(const __m128 *)__p; }
static __inline __m128 _mm_loadu_ps(const float *__p) { return *(const __m128 *)__p; }
static __inline __m128 _mm_load_ss(const float *__p) { return _mm_set_ss(*__p); }
static __inline __m128 _mm_load1_ps(const float *__p) { return _mm_set1_ps(*__p); }
static __inline __m128 _mm_loadr_ps(const float *__p) { __m128 __v = *(const __m128 *)__p; return _mm_shuffle_ps(__v, __v, 0x1b); }
#define _mm_load_ps1(p) _mm_load1_ps(p)
static __inline void _mm_store_ps(float *__p, __m128 __v) { *(__m128 *)__p = __v; }
static __inline void _mm_storeu_ps(float *__p, __m128 __v) { *(__m128 *)__p = __v; }
static __inline void _mm_stream_ps(float *__p, __m128 __v) { *(__m128 *)__p = __v; }
static __inline void _mm_store_ss(float *__p, __m128 __v) { *__p = _mm_cvtss_f32(__v); }
static __inline void _mm_store1_ps(float *__p, __m128 __v) { *(__m128 *)__p = _mm_shuffle_ps(__v, __v, 0); }
static __inline void _mm_storer_ps(float *__p, __m128 __v) { *(__m128 *)__p = _mm_shuffle_ps(__v, __v, 0x1b); }
#define _mm_store_ps1(p, v) _mm_store1_ps(p, v)
#define _MM_TRANSPOSE4_PS(r0, r1, r2, r3) do { \
	__m128 __t0 = _mm_unpacklo_ps(r0, r1), __t1 = _mm_unpacklo_ps(r2, r3); \
	__m128 __t2 = _mm_unpackhi_ps(r0, r1), __t3 = _mm_unpackhi_ps(r2, r3); \
	(r0) = _mm_movelh_ps(__t0, __t1); (r1) = _mm_movehl_ps(__t1, __t0); \
	(r2) = _mm_movelh_ps(__t2, __t3); (r3) = _mm_movehl_ps(__t3, __t2); } while (0)
#include <emmintrin.h>
#endif
`,
	"emmintrin.h": `#ifndef _EMMINTRIN_H
#define _EMMINTRIN_H
#include <xmmintrin.h>
typedef double __m128d __attribute__((__vector_size__(16), __may_alias__));
typedef long long __m128i __attribute__((__vector_size__(16), __may_alias__));
typedef double __m128d_u __attribute__((__vector_size__(16), __may_alias__, __aligned__(1)));
typedef long long __m128i_u __attribute__((__vector_size__(16), __may_alias__, __aligned__(1)));
typedef double __v2df __attribute__((__vector_size__(16)));
typedef long long __v2di __attribute__((__vector_size__(16)));
typedef unsigned long long __v2du __attribute__((__vector_size__(16)));
typedef int __v4si __attribute__((__vector_size__(16)));
typedef unsigned int __v4su __attribute__((__vector_size__(16)));
typedef short __v8hi __attribute__((__vector_size__(16)));
typedef unsigned short __v8hu __attribute__((__vector_size__(16)));
typedef char __v16qi __attribute__((__vector_size__(16)));
typedef signed char __v16qs __attribute__((__vector_size__(16)));
typedef unsigned char __v16qu __attribute__((__vector_size__(16)));
#define _MM_SHUFFLE2(a, b) (((a) << 1) | (b))
__m128d _mm_add_pd(__m128d a, __m128d b);
__m128d _mm_sub_pd(__m128d a, __m128d b);
__m128d _mm_mul_pd(__m128d a, __m128d b);
__m128d _mm_div_pd(__m128d a, __m128d b);
__m128d _mm_min_pd(__m128d a, __m128d b);
__m128d _mm_max_pd(__m128d a, __m128d b);
__m128d _mm_sqrt_pd(__m128d a);
__m128d _mm_add_sd(__m128d a, __m128d b);
__m128d _mm_sub_sd(__m128d a, __m128d b);
__m128d _mm_mul_sd(__m128d a, __m128d b);
__m128d _mm_div_sd(__m128d a, __m128d b);
__m128d _mm_min_sd(__m128d a, __m128d b);
__m128d _mm_max_sd(__m128d a, __m128d b);
__m128d _mm_sqrt_sd(__m128d a, __m128d b);
__m128d _mm_and_pd(__m128d a, __m128d b);
__m128d _mm_or_pd(__m128d a, __m128d b);
__m128d _mm_xor_pd(__m128d a, __m128d b);
__m128d _mm_andnot_pd(__m128d a, __m128d b);
__m128d _mm_cmpeq_pd(__m128d a, __m128d b);
__m128d _mm_cmplt_pd(__m128d a, __m128d b);
__m128d _mm_cmple_pd(__m128d a, __m128d b);
__m128d _mm_cmpgt_pd(__m128d a, __m128d b);
__m128d _mm_cmpge_pd(__m128d a, __m128d b);
__m128d _mm_cmpneq_pd(__m128d a, __m128d b);
__m128d _mm_cmpnlt_pd(__m128d a, __m128d b);
__m128d _mm_cmpnle_pd(__m128d a, __m128d b);
__m128d _mm_cmpngt_pd(__m128d a, __m128d b);
__m128d _mm_cmpnge_pd(__m128d a, __m128d b);
__m128d _mm_cmpunord_pd(__m128d a, __m128d b);
__m128d _mm_cmpord_pd(__m128d a, __m128d b);
__m128d _mm_cmpeq_sd(__m128d a, __m128d b);
__m128d _mm_cmplt_sd(__m128d a, __m128d b);
__m128d _mm_cmple_sd(__m128d a, __m128d b);
__m128d _mm_cmpgt_sd(__m128d a, __m128d b);
__m128d _mm_cmpge_sd(__m128d a, __m128d b);
__m128d _mm_cmpneq_sd(__m128d a, __m128d b);
__m128d _mm_cmpnlt_sd(__m128d a, __m128d b);
__m128d _mm_cmpnle_sd(__m128d a, __m128d b);
__m128d _mm_cmpngt_sd(__m128d a, __m128d b);
__m128d _mm_cmpnge_sd(__m128d a, __m128d b);
__m128d _mm_cmpunord_sd(__m128d a, __m128d b);
__m128d _mm_cmpord_sd(__m128d a, __m128d b);
int _mm_comieq_sd(__m128d a, __m128d b);
int _mm_comineq_sd(__m128d a, __m128d b);
int _mm_comilt_sd(__m128d a, __m128d b);
int _mm_comile_sd(__m128d a, __m128d b);
int _mm_comigt_sd(__m128d a, __m128d b);
int _mm_comige_sd(__m128d a, __m128d b);
__m128d _mm_unpacklo_pd(__m128d a, __m128d b);
__m128d _mm_unpackhi_pd(__m128d a, __m128d b);
__m128d _mm_move_sd(__m128d a, __m128d b);
__m128d _mm_shuffle_pd(__m128d a, __m128d b, unsigned char m);
int _mm_movemask_pd(__m128d a);
__m128d _mm_setzero_pd(void);
__m128d _mm_set_sd(double e);
__m128d _mm_set1_pd(double e);
__m128d _mm_set_pd(double b, double a);
__m128d _mm_setr_pd(double a, double b);
double _mm_cvtsd_f64(__m128d a);
int _mm_cvtsd_si32(__m128d a);
int _mm_cvttsd_si32(__m128d a);
long long _mm_cvtsd_si64(__m128d a);
long long _mm_cvttsd_si64(__m128d a);
__m128 _mm_cvtsd_ss(__m128 a, __m128d b);
__m128d _mm_cvtss_sd(__m128d a, __m128 b);
__m128d _mm_cvtsi32_sd(__m128d a, int b);
__m128d _mm_cvtsi64_sd(__m128d a, long long b);
__m128 _mm_cvtpd_ps(__m128d a);
__m128d _mm_cvtps_pd(__m128 a);
__m128i _mm_cvtpd_epi32(__m128d a);
__m128i _mm_cvttpd_epi32(__m128d a);
__m128d _mm_cvtepi32_pd(__m128i a);
__m128i _mm_cvtps_epi32(__m128 a);
__m128i _mm_cvttps_epi32(__m128 a);
__m128 _mm_cvtepi32_ps(__m128i a);
__m128i _mm_castps_si128(__m128 a);
__m128d _mm_castps_pd(__m128 a);
__m128 _mm_castpd_ps(__m128d a);
__m128i _mm_castpd_si128(__m128d a);
__m128 _mm_castsi128_ps(__m128i a);
__m128d _mm_castsi128_pd(__m128i a);
__m128i _mm_add_epi8(__m128i a, __m128i b);
__m128i _mm_add_epi16(__m128i a, __m128i b);
__m128i _mm_add_epi32(__m128i a, __m128i b);
__m128i _mm_add_epi64(__m128i a, __m128i b);
__m128i _mm_sub_epi8(__m128i a, __m128i b);
__m128i _mm_sub_epi16(__m128i a, __m128i b);
__m128i _mm_sub_epi32(__m128i a, __m128i b);
__m128i _mm_sub_epi64(__m128i a, __m128i b);
__m128i _mm_adds_epi8(__m128i a, __m128i b);
__m128i _mm_adds_epi16(__m128i a, __m128i b);
__m128i _mm_adds_epu8(__m128i a, __m128i b);
__m128i _mm_adds_epu16(__m128i a, __m128i b);
__m128i _mm_subs_epi8(__m128i a, __m128i b);
__m128i _mm_subs_epi16(__m128i a, __m128i b);
__m128i _mm_subs_epu8(__m128i a, __m128i b);
__m128i _mm_subs_epu16(__m128i a, __m128i b);
__m128i _mm_mullo_epi16(__m128i a, __m128i b);
__m128i _mm_mulhi_epi16(__m128i a, __m128i b);
__m128i _mm_mulhi_epu16(__m128i a, __m128i b);
__m128i _mm_mul_epu32(__m128i a, __m128i b);
__m128i _mm_madd_epi16(__m128i a, __m128i b);
__m128i _mm_sad_epu8(__m128i a, __m128i b);
__m128i _mm_avg_epu8(__m128i a, __m128i b);
__m128i _mm_avg_epu16(__m128i a, __m128i b);
__m128i _mm_min_epu8(__m128i a, __m128i b);
__m128i _mm_max_epu8(__m128i a, __m128i b);
__m128i _mm_min_epi16(__m128i a, __m128i b);
__m128i _mm_max_epi16(__m128i a, __m128i b);
__m128i _mm_and_si128(__m128i a, __m128i b);
__m128i _mm_or_si128(__m128i a, __m128i b);
__m128i _mm_xor_si128(__m128i a, __m128i b);
__m128i _mm_andnot_si128(__m128i a, __m128i b);
__m128i _mm_cmpeq_epi8(__m128i a, __m128i b);
__m128i _mm_cmpeq_epi16(__m128i a, __m128i b);
__m128i _mm_cmpeq_epi32(__m128i a, __m128i b);
__m128i _mm_cmpgt_epi8(__m128i a, __m128i b);
__m128i _mm_cmpgt_epi16(__m128i a, __m128i b);
__m128i _mm_cmpgt_epi32(__m128i a, __m128i b);
__m128i _mm_cmplt_epi8(__m128i a, __m128i b);
__m128i _mm_cmplt_epi16(__m128i a, __m128i b);
__m128i _mm_cmplt_epi32(__m128i a, __m128i b);
__m128i _mm_slli_epi16(__m128i a, int n);
__m128i _mm_slli_epi32(__m128i a, int n);
__m128i _mm_slli_epi64(__m128i a, int n);
__m128i _mm_srli_epi16(__m128i a, int n);
__m128i _mm_srli_epi32(__m128i a, int n);
__m128i _mm_srli_epi64(__m128i a, int n);
__m128i _mm_srai_epi16(__m128i a, int n);
__m128i _mm_srai_epi32(__m128i a, int n);
__m128i _mm_sll_epi16(__m128i a, __m128i n);
__m128i _mm_sll_epi32(__m128i a, __m128i n);
__m128i _mm_sll_epi64(__m128i a, __m128i n);
__m128i _mm_srl_epi16(__m128i a, __m128i n);
__m128i _mm_srl_epi32(__m128i a, __m128i n);
__m128i _mm_srl_epi64(__m128i a, __m128i n);
__m128i _mm_sra_epi16(__m128i a, __m128i n);
__m128i _mm_sra_epi32(__m128i a, __m128i n);
__m128i _mm_packs_epi16(__m128i a, __m128i b);
__m128i _mm_packs_epi32(__m128i a, __m128i b);
__m128i _mm_packus_epi16(__m128i a, __m128i b);
__m128i _mm_unpacklo_epi8(__m128i a, __m128i b);
__m128i _mm_unpacklo_epi16(__m128i a, __m128i b);
__m128i _mm_unpacklo_epi32(__m128i a, __m128i b);
__m128i _mm_unpacklo_epi64(__m128i a, __m128i b);
__m128i _mm_unpackhi_epi8(__m128i a, __m128i b);
__m128i _mm_unpackhi_epi16(__m128i a, __m128i b);
__m128i _mm_unpackhi_epi32(__m128i a, __m128i b);
__m128i _mm_unpackhi_epi64(__m128i a, __m128i b);
__m128i _mm_shuffle_epi32(__m128i a, unsigned char m);
__m128i _mm_shufflelo_epi16(__m128i a, unsigned char m);
__m128i _mm_shufflehi_epi16(__m128i a, unsigned char m);
int _mm_movemask_epi8(__m128i a);
int _mm_extract_epi16(__m128i a, unsigned char n);
__m128i _mm_insert_epi16(__m128i a, int e, unsigned char n);
__m128i _mm_setzero_si128(void);
__m128i _mm_set1_epi8(char e);
__m128i _mm_set1_epi16(short e);
__m128i _mm_set1_epi32(int e);
__m128i _mm_set1_epi64x(long long e);
__m128i _mm_set_epi64x(long long b, long long a);
__m128i _mm_cvtsi32_si128(int a);
__m128i _mm_cvtsi64_si128(long long a);
int _mm_cvtsi128_si32(__m128i a);
long long _mm_cvtsi128_si64(__m128i a);
__m128i _mm_move_epi64(__m128i a);
__m128i _mm_mm_alignr(__m128i a, __m128i b, unsigned char n);
static __inline void _mm_lfence(void) { __cc_atomic_fence(); }
static __inline void _mm_mfence(void) { __cc_atomic_fence(); }
#define _mm_clflush(p) ((void)(p))
#define _mm_undefined_pd() _mm_setzero_pd()
#define _mm_undefined_si128() _mm_setzero_si128()
#define _mm_set_pd1(e) _mm_set1_pd(e)
#define _mm_set1_epi64(e) _mm_set1_epi64x((long long)(e))
#define _mm_cvtsi128_si64x(a) _mm_cvtsi128_si64(a)
#define _mm_cvtsi64x_si128(a) _mm_cvtsi64_si128(a)
#define _mm_cvtsd_si64x(a) _mm_cvtsd_si64(a)
#define _mm_cvttsd_si64x(a) _mm_cvttsd_si64(a)
#define _mm_cvtsi64x_sd(a, b) _mm_cvtsi64_sd(a, b)
#define _mm_ucomieq_sd _mm_comieq_sd
#define _mm_ucomineq_sd _mm_comineq_sd
#define _mm_ucomilt_sd _mm_comilt_sd
#define _mm_ucomile_sd _mm_comile_sd
#define _mm_ucomigt_sd _mm_comigt_sd
#define _mm_ucomige_sd _mm_comige_sd
#define __cc_b8(e, n) ((unsigned long long)(unsigned char)(e) << (n))
#define __cc_b16(e, n) ((unsigned long long)(unsigned short)(e) << (n))
#define __cc_b32(e, n) ((unsigned long long)(unsigned int)(e) << (n))
static __inline __m128i _mm_set_epi8(char __p, char __o, char __n, char __m, char __l, char __k, char __j, char __i, char __h, char __g, char __f, char __e, char __d, char __c, char __b, char __a) {
	return _mm_set_epi64x((long long)(__cc_b8(__i, 0) | __cc_b8(__j, 8) | __cc_b8(__k, 16) | __cc_b8(__l, 24) | __cc_b8(__m, 32) | __cc_b8(__n, 40) | __cc_b8(__o, 48) | __cc_b8(__p, 56)),
		(long long)(__cc_b8(__a, 0) | __cc_b8(__b, 8) | __cc_b8(__c, 16) | __cc_b8(__d, 24) | __cc_b8(__e, 32) | __cc_b8(__f, 40) | __cc_b8(__g, 48) | __cc_b8(__h, 56)));
}
static __inline __m128i _mm_setr_epi8(char __a, char __b, char __c, char __d, char __e, char __f, char __g, char __h, char __i, char __j, char __k, char __l, char __m, char __n, char __o, char __p) {
	return _mm_set_epi64x((long long)(__cc_b8(__i, 0) | __cc_b8(__j, 8) | __cc_b8(__k, 16) | __cc_b8(__l, 24) | __cc_b8(__m, 32) | __cc_b8(__n, 40) | __cc_b8(__o, 48) | __cc_b8(__p, 56)),
		(long long)(__cc_b8(__a, 0) | __cc_b8(__b, 8) | __cc_b8(__c, 16) | __cc_b8(__d, 24) | __cc_b8(__e, 32) | __cc_b8(__f, 40) | __cc_b8(__g, 48) | __cc_b8(__h, 56)));
}
static __inline __m128i _mm_set_epi16(short __h, short __g, short __f, short __e, short __d, short __c, short __b, short __a) {
	return _mm_set_epi64x((long long)(__cc_b16(__e, 0) | __cc_b16(__f, 16) | __cc_b16(__g, 32) | __cc_b16(__h, 48)),
		(long long)(__cc_b16(__a, 0) | __cc_b16(__b, 16) | __cc_b16(__c, 32) | __cc_b16(__d, 48)));
}
static __inline __m128i _mm_setr_epi16(short __a, short __b, short __c, short __d, short __e, short __f, short __g, short __h) {
	return _mm_set_epi64x((long long)(__cc_b16(__e, 0) | __cc_b16(__f, 16) | __cc_b16(__g, 32) | __cc_b16(__h, 48)),
		(long long)(__cc_b16(__a, 0) | __cc_b16(__b, 16) | __cc_b16(__c, 32) | __cc_b16(__d, 48)));
}
static __inline __m128i _mm_set_epi32(int __d, int __c, int __b, int __a) {
	return _mm_set_epi64x((long long)(__cc_b32(__c, 0) | __cc_b32(__d, 32)), (long long)(__cc_b32(__a, 0) | __cc_b32(__b, 32)));
}
static __inline __m128i _mm_setr_epi32(int __a, int __b, int __c, int __d) {
	return _mm_set_epi64x((long long)(__cc_b32(__c, 0) | __cc_b32(__d, 32)), (long long)(__cc_b32(__a, 0) | __cc_b32(__b, 32)));
}
#define _mm_slli_si128(a, n) _mm_mm_alignr(a, _mm_setzero_si128(), (n) & 0xf0 ? 0 : 16 - ((n) & 15))
#define _mm_srli_si128(a, n) _mm_mm_alignr(_mm_setzero_si128(), a, (n) & 0xf0 ? 16 : (n) & 15)
#define _mm_bslli_si128 _mm_slli_si128
#define _mm_bsrli_si128 _mm_srli_si128
static __inline __m128i _mm_load_si128(const __m128i *__p) { return *__p; }
static __inline __m128i _mm_loadu_si128(const __m128i *__p) { return *__p; }
static __inline void _mm_store_si128(__m128i *__p, __m128i __v) { *__p = __v; }
static __inline void _mm_storeu_si128(__m128i *__p, __m128i __v) { *__p = __v; }
static __inline void _mm_stream_si128(__m128i *__p, __m128i __v) { *__p = __v; }
static __inline void _mm_stream_si32(int *__p, int __v) { *__p = __v; }
static __inline void _mm_stream_si64(long long *__p, long long __v) { *__p = __v; }
static __inline __m128i _mm_loadl_epi64(const __m128i *__p) { return _mm_cvtsi64_si128(*(const long long *)(const char *)__p); }
static __inline void _mm_storel_epi64(__m128i *__p, __m128i __v) { *(long long *)(char *)__p = _mm_cvtsi128_si64(__v); }
static __inline __m128i _mm_loadu_si64(const void *__p) { return _mm_cvtsi64_si128(*(const long long *)__p); }
static __inline __m128i _mm_loadu_si32(const void *__p) { return _mm_cvtsi32_si128(*(const int *)__p); }
static __inline __m128i _mm_loadu_si16(const void *__p) { return _mm_cvtsi32_si128(*(const unsigned short *)__p); }
static __inline void _mm_storeu_si64(void *__p, __m128i __v) { *(long long *)__p = _mm_cvtsi128_si64(__v); }
static __inline void _mm_storeu_si32(void *__p, __m128i __v) { *(int *)__p = _mm_cvtsi128_si32(__v); }
static __inline void _mm_storeu_si16(void *__p, __m128i __v) { *(short *)__p = (short)_mm_cvtsi128_si32(__v); }
static __inline void _mm_maskmoveu_si128(__m128i __v, __m128i __m, char *__p) {
	for (int __i = 0; __i < 16; __i++)
		if (((__v16qs)__m)[__i] < 0)
			__p[__i] = ((__v16qi)__v)[__i];
}
static __inline __m128d _mm_load_pd(const double *__p) { return *(const __m128d *)__p; }
static __inline __m128d _mm_loadu_pd(const double *__p) { return *(const __m128d *)__p; }
static __inline __m128d _mm_load_sd(const double *__p) { return _mm_set_sd(*__p); }
static __inline __m128d _mm_load1_pd(const double *__p) { return _mm_set1_pd(*__p); }
static __inline __m128d _mm_loadr_pd(const double *__p) { __m128d __v = *(const __m128d *)__p; return _mm_shuffle_pd(__v, __v, 1); }
static __inline __m128d _mm_loadl_pd(__m128d __a, const double *__p) { return _mm_move_sd(__a, _mm_set_sd(*__p)); }
static __inline __m128d _mm_loadh_pd(__m128d __a, const double *__p) { return _mm_unpacklo_pd(__a, _mm_set_sd(*__p)); }
#define _mm_load_pd1(p) _mm_load1_pd(p)
static __inline void _mm_store_pd(double *__p, __m128d __v) { *(__m128d *)__p = __v; }
static __inline void _mm_storeu_pd(double *__p, __m128d __v) { *(__m128d *)__p = __v; }
static __inline void _mm_stream_pd(double *__p, __m128d __v) { *(__m128d *)__p = __v; }
static __inline void _mm_store_sd(double *__p, __m128d __v) { *__p = _mm_cvtsd_f64(__v); }
static __inline void _mm_storel_pd(double *__p, __m128d __v) { *__p = _mm_cvtsd_f64(__v); }
static __inline void _mm_storeh_pd(double *__p, __m128d __v) { *__p = _mm_cvtsd_f64(_mm_unpackhi_pd(__v, __v)); }
static __inline void _mm_store1_pd(double *__p, __m128d __v) { *(__m128d *)__p = _mm_unpacklo_pd(__v, __v); }
static __inline void _mm_storer_pd(double *__p, __m128d __v) { *(__m128d *)__p = _mm_shuffle_pd(__v, __v, 1); }
#define _mm_store_pd1(p, v) _mm_store1_pd(p, v)
typedef long long __m64;
static __inline __m128 _mm_loadl_pi(__m128 __a, const __m64 *__p) { return _mm_castpd_ps(_mm_loadl_pd(_mm_castps_pd(__a), (const double *)__p)); }
static __inline __m128 _mm_loadh_pi(__m128 __a, const __m64 *__p) { return _mm_castpd_ps(_mm_loadh_pd(_mm_castps_pd(__a), (const double *)__p)); }
static __inline void _mm_storel_pi(__m64 *__p, __m128 __v) { _mm_storel_pd((double *)__p, _mm_castps_pd(__v)); }
static __inline void _mm_storeh_pi(__m64 *__p, __m128 __v) { _mm_storeh_pd((double *)__p, _mm_castps_pd(__v)); }
#endif
`,
	"pmmintrin.h": `#ifndef _PMMINTRIN_H
#define _PMMINTRIN_H
#include <emmintrin.h>
__m128 _mm_addsub_ps(__m128 a, __m128 b);
__m128d _mm_addsub_pd(__m128d a, __m128d b);
__m128 _mm_hadd_ps(__m128 a, __m128 b);
__m128d _mm_hadd_pd(__m128d a, __m128d b);
__m128 _mm_hsub_ps(__m128 a, __m128 b);
__m128d _mm_hsub_pd(__m128d a, __m128d b);
__m128 _mm_movehdup_ps(__m128 a);
__m128 _mm_moveldup_ps(__m128 a);
__m128d _mm_movedup_pd(__m128d a);
#define _MM_DENORMALS_ZERO_MASK 0x0040
#define _MM_DENORMALS_ZERO_ON 0x0040
#define _MM_DENORMALS_ZERO_OFF 0x0000
#define _MM_SET_DENORMALS_ZERO_MODE(m) _mm_setcsr(m)
#define _MM_GET_DENORMALS_ZERO_MODE() (_mm_getcsr() & _MM_DENORMALS_ZERO_MASK)
static __inline __m128i _mm_lddqu_si128(const __m128i *__p) { return *__p; }
static __inline __m128d _mm_loaddup_pd(const double *__p) { return _mm_set1_pd(*__p); }
#endif
`,
	"tmmintrin.h": `#ifndef _TMMINTRIN_H
#define _TMMINTRIN_H
#include <pmmintrin.h>
__m128i _mm_abs_epi8(__m128i a);
__m128i _mm_abs_epi16(__m128i a);
__m128i _mm_abs_epi32(__m128i a);
__m128i _mm_shuffle_epi8(__m128i a, __m128i b);
__m128i _mm_maddubs_epi16(__m128i a, __m128i b);
__m128i _mm_mulhrs_epi16(__m128i a, __m128i b);
__m128i _mm_sign_epi8(__m128i a, __m128i b);
__m128i _mm_sign_epi16(__m128i a, __m128i b);
__m128i _mm_sign_epi32(__m128i a, __m128i b);
__m128i _mm_hadd_epi16(__m128i a, __m128i b);
__m128i _mm_hadd_epi32(__m128i a, __m128i b);
__m128i _mm_hadds_epi16(__m128i a, __m128i b);
__m128i _mm_hsub_epi16(__m128i a, __m128i b);
__m128i _mm_hsub_epi32(__m128i a, __m128i b);
__m128i _mm_hsubs_epi16(__m128i a, __m128i b);
#define _mm_alignr_epi8(a, b, n) _mm_mm_alignr(a, b, n)
#endif
`,
	"smmintrin.h": `#ifndef _SMMINTRIN_H
#define _SMMINTRIN_H
#include <tmmintrin.h>
#define _MM_FROUND_TO_NEAREST_INT 0
#define _MM_FROUND_TO_NEG_INF 1
#define _MM_FROUND_TO_POS_INF 2
#define _MM_FROUND_TO_ZERO 3
#define _MM_FROUND_CUR_DIRECTION 4
#define _MM_FROUND_RAISE_EXC 0
#define _MM_FROUND_NO_EXC 8
#define _MM_FROUND_NINT 0
#define _MM_FROUND_FLOOR 1
#define _MM_FROUND_CEIL 2
#define _MM_FROUND_TRUNC 3
#define _MM_FROUND_RINT 4
#define _MM_FROUND_NEARBYINT 12
__m128 _mm_blend_ps(__m128 a, __m128 b, unsigned char m);
__m128d _mm_blend_pd(__m128d a, __m128d b, unsigned char m);
__m128i _mm_blend_epi16(__m128i a, __m128i b, unsigned char m);
__m128 _mm_blendv_ps(__m128 a, __m128 b, __m128 m);
__m128d _mm_blendv_pd(__m128d a, __m128d b, __m128d m);
__m128i _mm_blendv_epi8(__m128i a, __m128i b, __m128i m);
__m128 _mm_dp_ps(__m128 a, __m128 b, unsigned char m);
__m128d _mm_dp_pd(__m128d a, __m128d b, unsigned char m);
__m128 _mm_insert_ps(__m128 a, __m128 b, unsigned char m);
int _mm_extract_ps(__m128 a, unsigned char n);
int _mm_extract_epi8(__m128i a, unsigned char n);
int _mm_extract_epi32(__m128i a, unsigned char n);
long long _mm_extract_epi64(__m128i a, unsigned char n);
__m128i _mm_insert_epi8(__m128i a, int e, unsigned char n);
__m128i _mm_insert_epi32(__m128i a, int e, unsigned char n);
__m128i _mm_insert_epi64(__m128i a, long long e, unsigned char n);
__m128i _mm_cmpeq_epi64(__m128i a, __m128i b);
__m128i _mm_max_epi8(__m128i a, __m128i b);
__m128i _mm_min_epi8(__m128i a, __m128i b);
__m128i _mm_max_epu16(__m128i a, __m128i b);
__m128i _mm_min_epu16(__m128i a, __m128i b);
__m128i _mm_max_epi32(__m128i a, __m128i b);
__m128i _mm_min_epi32(__m128i a, __m128i b);
__m128i _mm_max_epu32(__m128i a, __m128i b);
__m128i _mm_min_epu32(__m128i a, __m128i b);
__m128i _mm_mullo_epi32(__m128i a, __m128i b);
__m128i _mm_mul_epi32(__m128i a, __m128i b);
__m128i _mm_packus_epi32(__m128i a, __m128i b);
__m128i _mm_minpos_epu16(__m128i a);
__m128i _mm_mpsadbw_epu8(__m128i a, __m128i b, unsigned char m);
__m128 _mm_round_ps(__m128 a, unsigned char m);
__m128d _mm_round_pd(__m128d a, unsigned char m);
__m128 _mm_round_ss(__m128 a, __m128 b, unsigned char m);
__m128d _mm_round_sd(__m128d a, __m128d b, unsigned char m);
__m128 _mm_floor_ps(__m128 a);
__m128 _mm_ceil_ps(__m128 a);
__m128d _mm_floor_pd(__m128d a);
__m128d _mm_ceil_pd(__m128d a);
__m128 _mm_floor_ss(__m128 a, __m128 b);
__m128 _mm_ceil_ss(__m128 a, __m128 b);
__m128d _mm_floor_sd(__m128d a, __m128d b);
__m128d _mm_ceil_sd(__m128d a, __m128d b);
__m128i _mm_cvtepi8_epi16(__m128i a);
__m128i _mm_cvtepi8_epi32(__m128i a);
__m128i _mm_cvtepi8_epi64(__m128i a);
__m128i _mm_cvtepi16_epi32(__m128i a);
__m128i _mm_cvtepi16_epi64(__m128i a);
__m128i _mm_cvtepi32_epi64(__m128i a);
__m128i _mm_cvtepu8_epi16(__m128i a);
__m128i _mm_cvtepu8_epi32(__m128i a);
__m128i _mm_cvtepu8_epi64(__m128i a);
__m128i _mm_cvtepu16_epi32(__m128i a);
__m128i _mm_cvtepu16_epi64(__m128i a);
__m128i _mm_cvtepu32_epi64(__m128i a);
int _mm_testz_si128(__m128i a, __m128i b);
int _mm_testc_si128(__m128i a, __m128i b);
int _mm_testnzc_si128(__m128i a, __m128i b);
#define _mm_test_all_zeros(a, m) _mm_testz_si128(a, m)
#define _mm_test_mix_ones_zeros(a, m) _mm_testnzc_si128(a, m)
static __inline int _mm_test_all_ones(__m128i __a) { return _mm_testc_si128(__a, _mm_cmpeq_epi32(__a, __a)); }
static __inline __m128i _mm_stream_load_si128(__m128i *__p) { return *__p; }
#endif
`,
	"nmmintrin.h": `#ifndef _NMMINTRIN_H
#define _NMMINTRIN_H
#include <smmintrin.h>
__m128i _mm_cmpgt_epi64(__m128i a, __m128i b);
unsigned int _mm_crc32_u8(unsigned int c, unsigned char v);
unsigned int _mm_crc32_u16(unsigned int c, unsigned short v);
unsigned int _mm_crc32_u32(unsigned int c, unsigned int v);
unsigned long long _mm_crc32_u64(unsigned long long c, unsigned long long v);
#include <popcntintrin.h>
#endif
`,
	"popcntintrin.h": `#ifndef _POPCNTINTRIN_H
#define _POPCNTINTRIN_H
int _mm_popcnt_u32(unsigned int a);
long long _mm_popcnt_u64(unsigned long long a);
#endif
`,
	"immintrin.h": "#include <nmmintrin.h>\n",
	"x86intrin.h": "#include <immintrin.h>\n",
}
