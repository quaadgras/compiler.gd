// execinfo.h: backtrace and backtrace_symbols_fd, which say the functions
// that the program is in (what is printed is compared as far as whether
// the function itself is in it; a C library without them, musl's (its header has no library behind it), prints
// what they would).
#include <stdio.h>
#if defined(__GD_CC__) || defined(__GLIBC__)
#include <execinfo.h>
#define HAVE_EXECINFO 1
#endif
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static int __attribute__((noinline)) inner(void) {
#ifndef HAVE_EXECINFO
	return 1; // (musl has none: what gcc prints there)
#else
	void *pcs[16];
	int n = backtrace(pcs, 16);
	char **names = backtrace_symbols(pcs, n);
	int found = 0;
	for (int i = 0; i < n; i++)
		if (names[i] && strstr(names[i], "inner"))
			found = 1;
	free(names);
	return n > 1 && found;
#endif
}

int main(void) {
	printf("found %d\n", inner());
	return 0;
}
