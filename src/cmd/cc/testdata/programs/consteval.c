// Calls that the Go compiler evaluates (doc/gd/consteval.md): what they
// print is what gcc's program prints.
#include <stdio.h>
#include <string.h>
#include <stdlib.h>

static unsigned hash(const char *s) {
	unsigned h = 2166136261u;
	for (; *s; s++) h = (h ^ (unsigned char)*s) * 16777619u;
	return h;
}
static int count(const char *s, char c) { int n = 0; while (*s) if (*s++ == c) n++; return n; }
static int last(const char *s) { const char *e = s; while (*e) e++; return e[-1]; }
static long length(const char *s) { const char *e = s; while (*e) e++; return e - s; }
static int atoi2(const char *s) { int n = 0; for (int i = 0; s[i] >= '0' && s[i] <= '9'; i++) n = n*10 + (s[i]-'0'); return n; }
static int fib(int n) { return n < 2 ? n : fib(n-1) + fib(n-2); }
static int buf(int n) {
	int a[8];
	int *p = a;
	for (int i = 0; i < 8; i++) *p++ = i*n;
	int s = 0;
	for (p = a; p < a+8; p++) s += *p;
	for (p = a+7; p >= a+4; p--) s -= p[0] / 2;
	return s + (int)(p - a);
}
static int swap(int n) { int a = n, b = 2; int *p = &a, *q = &b; int t = *p; *p = *q; *q = t; return a*10+b; }
static int reverse(const char *s) {
	char b[16];
	int n = (int)strlen(s);
	for (int i = 0; i < n; i++) b[i] = s[n-1-i];
	b[n] = 0;
	return strcmp(b, "olleh") == 0 ? b[0] : -1;
}
static unsigned char wrap(unsigned char c) { return c * 7 + 200; }
static short narrow(int x) { return (short)(x * 1000); }

struct pt { int x, y; };
static int dist(struct pt a, struct pt b) { int dx = a.x-b.x, dy = a.y-b.y; return dx*dx+dy*dy; }
static int sum(const int *v, int n) { int s = 0; for (int i = 0; i < n; i++) s += v[i]; return s; }
static int bump(int *p) { return ++*p; }
static int memory(int n) {
	int *a = malloc(n * sizeof(int));
	memset(a, 0, n * sizeof(int));
	for (int i = 0; i < n; i++) a[i] += i;
	int b[4];
	memcpy(b, a + 1, sizeof b);
	char s[8];
	memcpy(s, "abc", 4);
	memset(s + 1, 'z', 1);
	struct pt p = {1, 2}, q;
	memcpy(&q, &p, sizeof q);
	short w[3];
	memset(w, 0x11, sizeof w);
	void *raw = malloc(16);
	memset(raw, 0, 16);
	long *lp = raw;
	lp[1] = 5;
	char *c = calloc(4, 1);
	c[2] = 3;
	int r = b[0] + b[3] + s[1] + s[2] + q.y + w[2] + (int)lp[0] + (int)lp[1] + c[2] + c[3];
	free(a);
	return r;
}

int main(void) {
	struct pt a = {1, 2}, b = {4, 6};
	int v[4] = {1, 2, 3, 4};
	int k = 0, t = 0;
	for (int i = 0; i < 3; i++) t += bump(&k);
	int once = 10;
	printf("%d %d %d %d %d %d\n", memory(8), dist(a, b), dist((struct pt){1, 2}, (struct pt){4, 6}), sum(v, 4), t, bump(&once));
	for (int i = 0; i < 2; i++) printf("%d ", dist((struct pt){i, 2}, (struct pt){4, 6}) + dist((struct pt){3, 3}, (struct pt){0, 7}));

	printf("%u %d %d %ld %d %d\n", hash("hello"), count("banana", 'a'), last("xyz"), length("four"), atoi2("1234x"), fib(10));
	printf("%d %d %d %zu %d\n", buf(3), swap(7), reverse("hello"), strlen("abc"), strcmp("abc", "abd"));
	printf("%d %d\n", wrap(99), narrow(123456));
	return 0;
}
