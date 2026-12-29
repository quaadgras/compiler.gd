// The library of main.c, made by gcc.
#include <pthread.h>
#include <signal.h>
#include <stdlib.h>
#include <unistd.h>

// What is a thread's own. A thread that is made after the library is loaded
// has it right below its thread pointer (musl), which is where Go's g would
// be if the thread pointer were Go's: it is no address.
static __thread long own[4] = { -1, -1, -1, -1 };

long lib_own(void) { return own[3]; }
int lib_back(int (*cb)(int), int n) { return cb(n); }

struct job { int (*cb)(int); int n; long before, after; volatile int back; };
static void *run(void *arg) {
	struct job *j = arg;
	own[3] = j->n;
	j->before = own[3];
	j->n = j->cb(j->n);
	j->back = 1;
	// The thread is native code's again, and signals come to it.
	usleep(50000);
	j->n += j->cb(j->n);
	usleep(50000);
	j->after = own[3];
	return arg;
}

// Has a thread of its own call cb, with signals coming to it in each state
// that it is in: SIGURG, by which Go's runtime stops a goroutine. If n is odd
// none comes before cb has returned, since one that comes to the thread
// before Go has seen it is blocked there from then on.
int lib_thread(int (*cb)(int), int n, int *same) {
	struct job j = { cb, n };
	pthread_t t;
	void *r;
	if (pthread_create(&t, 0, run, &j))
		return -1;
	while (n % 2 && !j.back)
		usleep(1000);
	for (int i = 0; i < 100; i++) {
		pthread_kill(t, SIGURG);
		usleep(1000);
	}
	pthread_join(t, &r);
	*same = r == &j && j.before == n && j.after == n;
	return j.n;
}
