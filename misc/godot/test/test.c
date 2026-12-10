#include <math.h>
#include <stdint.h>
uintptr_t test_add(uintptr_t a, uintptr_t b) { return a + b; }
int32_t test_mixed(int8_t a, uint16_t b, int32_t c, float d, double e, int64_t *p, const char *s, uintptr_t n) {
	return a + b + c + (int32_t)d + (int32_t)e + (int32_t)*p + (int32_t)n + s[0];
}
uintptr_t test_many(uintptr_t a, uintptr_t b, uintptr_t c, uintptr_t d, uintptr_t e, uintptr_t f, uintptr_t g, uintptr_t h, uintptr_t i, uintptr_t j, double x) {
	return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h + 9 * i + 10 * j + (uintptr_t)(x * 2);
}
struct pair { uintptr_t lo, hi; };
struct pair test_pair(uintptr_t a) { return (struct pair){a + 1, a * 2}; }
double test_sqrt(double x) { return sqrt(x); }
float test_half(float x) { return x / 2; }
struct vec2 { float x, y; };
struct vec2 test_vec2(float x, float y) { return (struct vec2){x, y}; }
static int nones;
void test_none(void) { nones++; }
uintptr_t test_addr(void) { return (uintptr_t)test_add; }

#include <pthread.h>
void go_callback(uintptr_t n, void *frame);
uintptr_t test_callback(uintptr_t n, void *frame, uintptr_t times) {
	uintptr_t first = ((uintptr_t *)frame)[0];
	for (uintptr_t i = 0; i < times; i++) {
		if (times > 1) ((uintptr_t *)frame)[0] = first;
		go_callback(n, frame);
	}
	return times;
}
struct threadcall { uintptr_t n, times, sum; };
static void *thread(void *p) {
	struct threadcall *t = p;
	for (uintptr_t i = 0; i < t->times; i++) {
		uintptr_t w[6] = {1, 2, 3, 4, 5, 6};
		go_callback(t->n, w);
		t->sum += w[0];
	}
	return 0;
}
uintptr_t test_callback_thread(uintptr_t n, uintptr_t times) {
	struct threadcall t = {n, times, 0};
	pthread_t th;
	pthread_create(&th, 0, thread, &t);
	pthread_join(th, 0);
	return t.sum;
}
