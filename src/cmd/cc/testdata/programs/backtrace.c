// execinfo.h: backtrace and backtrace_symbols, which say the functions
// that the program is in: what is printed is whether the function itself
// is among them. gcc's program prints what they would say: musl has
// none (its header has no library behind it), and glibc's names no
// function that is static.
#include <stdio.h>
#if defined(__GD_CC__)
#include <execinfo.h>
#define HAVE_EXECINFO 1
#endif
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static int __attribute__((noinline)) inner(void) {
#ifndef HAVE_EXECINFO
	return 1; // (gcc's: what a backtrace with the names would find)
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
