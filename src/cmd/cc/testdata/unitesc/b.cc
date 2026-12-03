#include <stdio.h>
#include "v.h"
static int deep(int n) { volatile char buf[256]; buf[0] = n; return n ? deep(n - 1) + buf[0] - n + 1 : 0; }
int main() {
	Vec a = {1, 2, 3};
	float s = sum(&a);
	Vec b = {4, 5, 6};
	keep(&b);
	Vec c = {7, 8, 9};
	float t = pass(&c)->z;
	deep(3000);
	printf("%g %g %g\n", s, kept->y, t);
}
