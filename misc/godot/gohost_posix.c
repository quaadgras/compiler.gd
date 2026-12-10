// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// gohost.h for a system that has POSIX's threads and mmap, to try a
// GOOS=godot program without an engine: see run.sh.

#define _GNU_SOURCE
#include "gohost.h"

#include <errno.h>
#include <pthread.h>
#include <sched.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/mman.h>
#include <sys/random.h>
#include <time.h>
#include <unistd.h>

#ifndef GOHOST_EXIT
#define GOHOST_EXIT(code) _exit((int)(code))
#endif

void gohost_exit(uintptr_t code) { GOHOST_EXIT(code); }

uintptr_t gohost_write(uintptr_t fd, const void *p, uintptr_t n) {
	return (uintptr_t)write((int)fd, p, n);
}

static int prot(uintptr_t access) { return access ? PROT_READ | PROT_WRITE : PROT_NONE; }

void *gohost_map(void *addr, uintptr_t n, uintptr_t access) {
	void *p = mmap(addr, n, prot(access), MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
	return p == MAP_FAILED ? 0 : p;
}

void gohost_unmap(void *addr, uintptr_t n) { munmap(addr, n); }

uintptr_t gohost_protect(void *addr, uintptr_t n, uintptr_t access) {
	return mprotect(addr, n, prot(access)) != 0;
}

void gohost_discard(void *addr, uintptr_t n) { madvise(addr, n, MADV_DONTNEED); }

uintptr_t gohost_reserve(void *addr, uintptr_t n) {
	void *p = mmap(addr, n, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_FIXED_NOREPLACE | MAP_NORESERVE, -1, 0);
	if (p == MAP_FAILED) return 1;
	if (p != addr) {
		munmap(p, n);
		return 1;
	}
	madvise(p, n, MADV_NOHUGEPAGE);
	return 0;
}

static int64_t now(clockid_t clock) {
	struct timespec t;
	clock_gettime(clock, &t);
	return (int64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

int64_t gohost_nanotime(void) { return now(CLOCK_MONOTONIC); }
int64_t gohost_walltime(void) { return now(CLOCK_REALTIME); }

struct start {
	void (*fn)(void *);
	void *arg;
};

static void *start(void *p) {
	struct start s = *(struct start *)p;
	free(p);
	s.fn(s.arg);
	return 0;
}

uintptr_t gohost_thread(void (*fn)(void *), void *arg, uintptr_t stack) {
	pthread_attr_t attr;
	pthread_t thread;
	struct start *s = malloc(sizeof *s);
	if (!s) return 1;
	s->fn = fn;
	s->arg = arg;
	pthread_attr_init(&attr);
	pthread_attr_setstacksize(&attr, stack);
	pthread_attr_setdetachstate(&attr, PTHREAD_CREATE_DETACHED);
	int err = pthread_create(&thread, &attr, start, s);
	pthread_attr_destroy(&attr);
	if (err) free(s);
	return err != 0;
}

// Waiting is by the address: a thread that waits for one is woken with
// all that wait for an address of the same queue, and looks again.
#define QUEUES 251
static struct queue {
	pthread_mutex_t lock;
	pthread_cond_t wake;
} queues[QUEUES];

static pthread_once_t queues_once = PTHREAD_ONCE_INIT;

static void queues_init(void) {
	pthread_condattr_t attr;
	pthread_condattr_init(&attr);
	pthread_condattr_setclock(&attr, CLOCK_MONOTONIC);
	for (int i = 0; i < QUEUES; i++) {
		pthread_mutex_init(&queues[i].lock, 0);
		pthread_cond_init(&queues[i].wake, &attr);
	}
}

static struct queue *queue(uint32_t *addr) {
	pthread_once(&queues_once, queues_init);
	return &queues[((uintptr_t)addr >> 2) % QUEUES];
}

void gohost_wait(uint32_t *addr, uintptr_t value, int64_t ns) {
	struct queue *q = queue(addr);
	pthread_mutex_lock(&q->lock);
	if (__atomic_load_n(addr, __ATOMIC_SEQ_CST) == (uint32_t)value) {
		if (ns < 0) {
			pthread_cond_wait(&q->wake, &q->lock);
		} else {
			int64_t at = now(CLOCK_MONOTONIC) + ns;
			struct timespec t = {at / 1000000000, at % 1000000000};
			pthread_cond_timedwait(&q->wake, &q->lock, &t);
		}
	}
	pthread_mutex_unlock(&q->lock);
}

void gohost_wake(uint32_t *addr, uintptr_t n) {
	struct queue *q = queue(addr);
	pthread_mutex_lock(&q->lock);
	pthread_cond_broadcast(&q->wake);
	pthread_mutex_unlock(&q->lock);
}

void gohost_yield(void) { sched_yield(); }

void gohost_sleep(int64_t ns) {
	struct timespec t = {ns / 1000000000, ns % 1000000000};
	nanosleep(&t, 0);
}

void gohost_random(void *p, uintptr_t n) {
	unsigned char *b = p;
	while (n > 0) {
		ssize_t got = getrandom(b, n, 0);
		if (got < 0) {
			if (errno == EINTR) continue;
			abort();
		}
		b += got;
		n -= (uintptr_t)got;
	}
}

uintptr_t gohost_cpus(void) { return (uintptr_t)sysconf(_SC_NPROCESSORS_ONLN); }
uintptr_t gohost_pagesize(void) { return (uintptr_t)sysconf(_SC_PAGESIZE); }

#ifndef GOHOST_NO_MAIN
int main(void) {
	go_main();
	return 0;
}
#endif
