// Native code that runs for long, with signals coming meanwhile (the
// profiler's, which native_test.go starts): the library's thread
// pointer is in FS then, and Go's handler has to find its own.
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef unsigned long (*strlen_fn)(const char *);

int main(void) {
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc)
		libc = dlopen("libc.so", RTLD_NOW);
	strlen_fn len = (strlen_fn)dlsym(libc, "strlen");
	unsigned long n = 16 << 20;
	char *s = malloc(n);
	memset(s, 'x', n - 1);
	s[n - 1] = 0;
	unsigned long sum = 0;
	for (int i = 0; i < 3000; i++)
		sum += len(s + i);
	printf("sum %lu\n", sum);
	return 0;
}
