// A thread that native code makes has its maker's GS and a libc's
// thread pointer that Go knows nothing of: a signal that comes to it is
// not handled as one of the M's whose GS it is (sigtramp).
#include <dlfcn.h>
#include <stdio.h>

typedef int (*create_fn)(unsigned long *, void *, void *, void *);
typedef int (*kill_fn)(unsigned long, int);
typedef int (*join_fn)(unsigned long, void **);
typedef int (*usleep_fn)(unsigned);
typedef unsigned long (*strlen_fn)(const char *);

int main(void) {
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc)
		libc = dlopen("libc.so", RTLD_NOW);
	create_fn create = (create_fn)dlsym(libc, "pthread_create");
	kill_fn kill = (kill_fn)dlsym(libc, "pthread_kill");
	join_fn join = (join_fn)dlsym(libc, "pthread_join");
	usleep_fn usleep = (usleep_fn)dlsym(libc, "usleep");
	strlen_fn len = (strlen_fn)dlsym(libc, "strlen");
	unsigned long t = 0;
	// The thread's function is the library's own: it sleeps.
	int r = create(&t, 0, dlsym(libc, "sleep"), (void *)1);
	printf("create %d\n", r);
	usleep(100000);
	for (int i = 0; i < 3; i++) {
		printf("kill %d\n", kill(t, 23)); // SIGURG
		usleep(20000);
	}
	printf("join %d\n", join(t, 0));
	// And the program goes on calling.
	unsigned long sum = 0;
	for (int i = 0; i < 100000; i++)
		sum += len("native");
	printf("sum %lu\n", sum);
	return 0;
}
