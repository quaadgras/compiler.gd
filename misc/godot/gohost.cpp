// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// gohost.h with what the C and C++ standards have and nothing of a
// system's own, since a program for the engine runs wherever the engine
// does: memory is calloc's, a thread is a std::thread, and a thread waits
// by a mutex and a condition variable. (The Godot engine has the same of
// the same: its Memory, Thread and ConditionVariable are these.)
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

void gohost_random(void *p, uintptr_t n) {
	// (std::random_device is the system's source wherever the engine
	// is built today; an engine for a system where it is not has its
	// own function here.)
	static std::mutex lock;
	static std::random_device *device = new std::random_device;
	std::lock_guard<std::mutex> guard(lock);
	unsigned char *b = (unsigned char *)p;
	while (n > 0) {
		unsigned int word = (*device)();
		for (unsigned i = 0; i < 4 && n > 0; i++, n--) *b++ = (unsigned char)(word >> (8 * i));
	}
}

uintptr_t gohost_cpus(void) { return (uintptr_t)std::thread::hardware_concurrency(); }
uintptr_t gohost_pagesize(void) { return pagesize; }

#ifdef GOHOST_MAIN
int main(void) {
	go_main();
	return 0;
}
#endif
