// A thread that native code made calls back, and the callback calls native
// code again, which calls back in turn. All of it is that one thread, to Go's
// runtime (its signal stack, where its thread pointers are) and to the
// library (what is a thread's own).
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static long (*lib_own)(void);
static int (*lib_back)(int (*)(int), int);
static int (*lib_thread)(int (*)(int), int, int *);

static int calls, wrong;
static long want;

static int deep(int n) {
	calls++;
	free(memset(malloc(1000), 1, 1000));
	wrong += lib_own() != want;
	return n == 0 ? 0 : 1 + lib_back(deep, n - 1);
}

// The first call of native code calls back: none was made before it.
static int first(int n) {
	int r = lib_back(deep, n);
	for (int i = 0; i < 200; i++)
		r += lib_back(deep, 5) - 5;
	return r;
}

int main(int argc, char **argv) {
	void *lib = dlopen(getenv("NATIVE_LIB"), RTLD_NOW);
	if (!lib) {
		printf("dlopen: %s\n", dlerror());
		return 1;
	}
	lib_own = (long (*)(void))dlsym(lib, "lib_own");
	lib_back = (int (*)(int (*)(int), int))dlsym(lib, "lib_back");
	lib_thread = (int (*)(int (*)(int), int, int *))dlsym(lib, "lib_thread");
	for (int i = 0; i < 4; i++) {
		int same = 0;
		calls = wrong = 0;
		want = 10 + i;
		int r = lib_thread(first, 10 + i, &same);
		printf("%d, %d calls, %d with what is not the thread's, %d\n", r, calls, wrong, same);
	}
	// The program's own thread, after: it has nothing of theirs.
	want = -1;
	wrong = 0;
	printf("%d, %d wrong\n", first(3), wrong);
	return 0;
}
