// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// gohost.h with what the C and C++ standards have and little of a
// system's own, since a program for the engine runs wherever the engine
// does: memory is calloc's, a thread is a std::thread, and a thread waits
// by a mutex and a condition variable. (The Godot engine has the same of
// the same: its Memory, Thread and ConditionVariable are these.) Where the
// C library has POSIX's threads (pthread.h), as it has on the consoles
// that are not Windows, the threads and the waiting are those instead:
// the C++ library's are made of them, and are not always sound (see below).
//
// With GOHOST_MAIN it is a program by itself, to try one without an
// engine: see run.sh.

#include "gohost.h"

#include <atomic>
#include <chrono>
#include <condition_variable>
#include <cstdio>
#include <cstdlib>
#include <mutex>
#include <random>
#include <thread>

void (*gohost_exiting)(uintptr_t code);

void gohost_exit(uintptr_t code) {
	if (gohost_exiting) gohost_exiting(code);
	std::_Exit((int)code);
}

uintptr_t gohost_write(uintptr_t fd, const void *p, uintptr_t n) {
	FILE *f = fd == 2 ? stderr : stdout;
	uintptr_t wrote = (uintptr_t)std::fwrite(p, 1, n, f);
	std::fflush(f);
	return wrote;
}

static const uintptr_t pagesize = 4096;

void *gohost_alloc(uintptr_t n) {
	// (What is before the page is not given back: the program keeps
	// its memory.)
	void *p = std::calloc(1, n + pagesize);
	if (!p) return nullptr;
	return (void *)(((uintptr_t)p + pagesize - 1) & ~(pagesize - 1));
}

static int64_t nanoseconds(std::chrono::nanoseconds d) { return (int64_t)d.count(); }

int64_t gohost_nanotime(void) {
	// (From the first call, so that it is not a number that the
	// program takes for no time: zero.)
	static const auto start = std::chrono::steady_clock::now();
	return 1 + nanoseconds(std::chrono::duration_cast<std::chrono::nanoseconds>(std::chrono::steady_clock::now() - start));
}

int64_t gohost_walltime(void) {
	return nanoseconds(std::chrono::duration_cast<std::chrono::nanoseconds>(std::chrono::system_clock::now().time_since_epoch()));
}

#if !defined(_WIN32) && defined(__has_include) && __has_include(<pthread.h>) && !defined(GOHOST_STD_THREADS)
// POSIX's threads, wherever the C library has them, which is found by its
// header and not by a definition that a build could leave out: the C++
// library of the Switch's homebrew toolchain has std::thread, but a
// thread made with it does not start (nor does the call return), while
// the C library's threads there, which it has over the system's own, do.
// (GOHOST_STD_THREADS is for trying the C++ library's regardless.)
#include <pthread.h>
#include <sched.h>
#include <time.h>

namespace {
struct start {
	void (*fn)(void *);
	void *arg;
};
void *started(void *p) {
	start s = *(start *)p;
	delete (start *)p;
	s.fn(s.arg);
	return nullptr;
}
} // namespace

uintptr_t gohost_thread(void (*fn)(void *), void *arg) {
	pthread_t thread;
	start *s = new start{fn, arg};
	if (pthread_create(&thread, nullptr, started, s) != 0) {
		delete s;
		return 1;
	}
	pthread_detach(thread);
	return 0;
}

namespace {
struct queue {
	pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;
	pthread_cond_t wake = PTHREAD_COND_INITIALIZER;
};
const int nqueues = 251;
queue *queue_of(uint32_t *addr) {
	static queue *queues = new queue[nqueues];
	return &queues[((uintptr_t)addr >> 2) % nqueues];
}
} // namespace

void gohost_wait(uint32_t *addr, uintptr_t value, int64_t ns) {
	queue *q = queue_of(addr);
	pthread_mutex_lock(&q->lock);
	if (reinterpret_cast<std::atomic<uint32_t> *>(addr)->load() == (uint32_t)value) {
		if (ns < 0) {
			pthread_cond_wait(&q->wake, &q->lock);
		} else {
			timespec until;
			clock_gettime(CLOCK_REALTIME, &until);
			int64_t at = (int64_t)until.tv_sec * 1000000000 + until.tv_nsec + ns;
			until.tv_sec = (time_t)(at / 1000000000);
			until.tv_nsec = (long)(at % 1000000000);
			pthread_cond_timedwait(&q->wake, &q->lock, &until);
		}
	}
	pthread_mutex_unlock(&q->lock);
}

void gohost_wake(uint32_t *addr, uintptr_t n) {
	queue *q = queue_of(addr);
	pthread_mutex_lock(&q->lock);
	pthread_cond_broadcast(&q->wake);
	pthread_mutex_unlock(&q->lock);
}

void gohost_yield(void) { sched_yield(); }

void gohost_sleep(int64_t ns) {
	timespec t;
	t.tv_sec = (time_t)(ns / 1000000000);
	t.tv_nsec = (long)(ns % 1000000000);
	nanosleep(&t, nullptr);
}
#else
uintptr_t gohost_thread(void (*fn)(void *), void *arg) {
	try {
		std::thread(fn, arg).detach();
	} catch (...) {
		return 1;
	}
	return 0;
}

// Waiting is by the address: a thread that waits for one is woken with
// all that wait for an address of the same queue, and looks again. (The
// queues are never destroyed: threads wait in them as the process ends.)
namespace {
struct queue {
	std::mutex lock;
	std::condition_variable wake;
};
const int nqueues = 251;
queue *queue_of(uint32_t *addr) {
	static queue *queues = new queue[nqueues];
	return &queues[((uintptr_t)addr >> 2) % nqueues];
}
} // namespace

void gohost_wait(uint32_t *addr, uintptr_t value, int64_t ns) {
	queue *q = queue_of(addr);
	std::unique_lock<std::mutex> lock(q->lock);
	if (reinterpret_cast<std::atomic<uint32_t> *>(addr)->load() != (uint32_t)value) return;
	if (ns < 0) {
		q->wake.wait(lock);
	} else {
		q->wake.wait_for(lock, std::chrono::nanoseconds(ns));
	}
}

void gohost_wake(uint32_t *addr, uintptr_t n) {
	queue *q = queue_of(addr);
	std::lock_guard<std::mutex> lock(q->lock);
	q->wake.notify_all();
}

void gohost_yield(void) { std::this_thread::yield(); }

void gohost_sleep(int64_t ns) { std::this_thread::sleep_for(std::chrono::nanoseconds(ns)); }

#endif

bool (*gohost_entropy)(void *p, uintptr_t n);

void gohost_random(void *p, uintptr_t n) {
	if (gohost_entropy && gohost_entropy(p, n)) return;
	// (std::random_device is the system's source wherever the engine
	// is built today, and is what there is with no engine.)
	static std::mutex lock;
	static std::random_device *device = new std::random_device;
	std::lock_guard<std::mutex> guard(lock);
	unsigned char *b = (unsigned char *)p;
	while (n > 0) {
		unsigned int word = (*device)();
		for (unsigned i = 0; i < 4 && n > 0; i++, n--) *b++ = (unsigned char)(word >> (8 * i));
	}
}

#if defined(__aarch64__) && !defined(_WIN32)
// The thread pointer as the compiler has it, which is the register's
// value where the register is it, and what the C library answers where a
// thread's variables are found another way (a build for the Switch).
uintptr_t gohost_tp(void) { return (uintptr_t)__builtin_thread_pointer(); }
#else
uintptr_t gohost_tp(void) { return 0; }
#endif

#ifdef _WIN32
extern "C" __declspec(dllimport) unsigned long __stdcall TlsAlloc(void);

uintptr_t gohost_tls(void) {
	// (The first 64 of a thread's words are in its block, from 0x1480;
	// if there is none of them left, the word of the block that is
	// anybody's.)
	unsigned long slot = TlsAlloc();
	if (slot < 64) return 0x1480 + 8 * (uintptr_t)slot;
	return 0x28;
}
#endif

uintptr_t gohost_cpus(void) {
	// (Zero is "not known": one.)
	unsigned n = std::thread::hardware_concurrency();
	return n ? n : 1;
}
uintptr_t gohost_pagesize(void) { return pagesize; }

#ifdef GOHOST_MAIN
int main(void) {
	go_main();
	return 0;
}
#endif
