#include <stdio.h>
#include <stdint.h>
#include <stdlib.h>
struct it { unsigned char *p; };
static void grow(int n) { char b[4096]; b[n & 4095] = n; if (n > 0) grow(n - 1); else b[0]++; if (b[n & 4095] == 99 && n == 5000) puts(b); }
__attribute__((noinline)) static void keep(struct it *t) {
	unsigned char tmp[63];
	unsigned char *s = (unsigned char *)(((uintptr_t)tmp + 31) & ~(uintptr_t)31);
	for (int i = 0; i < 32; i++) s[i] = i;
	t->p = s + 8;
	grow(400);
	s[9] = 77;
	printf("%d %d\n", t->p[0], t->p[1]);
}
int main(void) { struct it *t = malloc(sizeof *t); keep(t); return 0; }
