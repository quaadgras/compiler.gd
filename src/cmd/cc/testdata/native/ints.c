// Integers that C keeps in pointers ((void *)-1, MAP_FAILED, a small
// handle) are given to native code as they are (internal/c23's addrOf):
// memmove with no bytes returns what it is given.
#include <dlfcn.h>
#include <stdio.h>

typedef void *(*memmove_fn)(void *, const void *, unsigned long);

int main(void) {
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc)
		libc = dlopen("libc.so", RTLD_NOW);
	memmove_fn mm = (memmove_fn)dlsym(libc, "memmove");
	long long values[] = {-1, -2, 5, 0x1000};
	for (int i = 0; i < 4; i++) {
		void *p = (void *)values[i];
		void *r = mm(p, p, 0);
		printf("%lld -> %lld, same: %d\n", values[i], (long long)r, r == p);
	}
	int x = 42;
	printf("address: %d\n", mm(&x, &x, 0) == (void *)&x);
	return 0;
}
