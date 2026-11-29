// GNU's attribute statement, __attribute__((fallthrough)); (libjpeg-turbo's
// FALLTHROUGH), with C23's [[fallthrough]];
#include <stdio.h>
static int f(int x) {
	int r = 0;
	switch (x) {
	case 0:
		r += 1;
		__attribute__((fallthrough));
	case 1:
		r += 10;
		[[fallthrough]];
	case 2:
		r += 100;
		break;
	}
	return r;
}
int main(void) { printf("%d %d %d\n", f(0), f(1), f(2)); return 0; }
