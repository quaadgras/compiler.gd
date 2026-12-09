// Thimble: runs a thasm program (see cmd/thasm). This is the bring-up
// engine: the program is a Linux arm64 Go program, and the system calls
// it makes are answered here with what macOS has.
#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <math.h>
#include <poll.h>
#include <os/os_sync_wait_on_address.h>
#include <pthread.h>
#include <sched.h>
#include <signal.h>
#include <stdatomic.h>
#include <stddef.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/time.h>
#include <time.h>
#include <unistd.h>

struct ctx {
	uint64_t g16, g17, g24, g25; // the program's values of the engine's registers
	uint64_t scr, vpc, gsp, hostsp;
	uint64_t x[31];
	uint64_t tid;
	// For an instruction that is run with other registers (see sideStream
	// of the translator): the registers stored, and where to go back to.
	uint64_t side[32];
	// The signals of a GOOS=godot program.
	uint64_t sigstack, insignal;
	_Atomic int answered; // an interrupt: 1 it is the program's now, 2 it could not be
	// incall is 1 from a gadget's call of a function of the engine's for the
	// program (a //gd:unsafe function) to its return. The program's
	// goroutine is counted as running Go there, which costs nothing, until
	// something needs it not to be: another thread that would interrupt
	// this one (sys_interrupt) or a call of the program by the function
	// (thimble_call) makes it 2, then 3 once the goroutine is as in a
	// system call, and the gadget, which makes it 0 only from 1, goes on
	// at the program's code for that (claims) in place of the call's end.
	_Atomic int incall;
	pthread_t thread;
	uint64_t callstack; // of a thread that is not the program's, for its calls of the program
	struct record {
		uint64_t x[31], sp, pc, kind, addr, flags;
		__uint128_t v[32];
	} record;
	// The program's stack pointer and return address at the call that
	// incall is of (what a claim is made with: sys_interrupt).
	uint64_t callsp, calllr;
	// The function of a call that the program is to enter a system call
	// for before it is made (thimble_eager).
	uint64_t eagerfn;
};
_Static_assert(offsetof(struct ctx, eagerfn) == 1440, "ctx");
_Static_assert(offsetof(struct ctx, callsp) == 1424, "ctx");
_Static_assert(offsetof(struct ctx, insignal) == 584, "ctx");
_Static_assert(offsetof(struct ctx, incall) == 596, "ctx");
_Static_assert(offsetof(struct record, sp) == 248 && offsetof(struct record, v) == 288, "record");
_Static_assert(offsetof(struct ctx, side) == 320, "ctx");
_Static_assert(offsetof(struct ctx, vpc) == 40, "ctx");
_Static_assert(offsetof(struct ctx, x) == 64, "ctx");

// The engine's gadgets, and those that a program has of its own (a set
// that does not have all of a program's: see thasm -set).
extern void *thimble_gadgets[], *thimble_extra[];
extern uint64_t thimble_ngadgets;
void thimble_enter(struct ctx *) __attribute__((noreturn));

// The host's functions that a program calls by number (SVC $number).
static int64_t host_add(int64_t a, int64_t b) { return a + b; }
void *thimble_host[65536] = { [1] = host_add };

static uint64_t pagesz;
static atomic_ulong tids = 1000;
static int verbose;

// The program's event descriptor (what its network poller is woken by):
// a pipe, whose reading end is the descriptor the program has.
static int event_r = -1, event_w = -1;
static uint64_t event_data;

static void die(const char *what) {
	fprintf(stderr, "thimble: %s: %s\n", what, strerror(errno));
	exit(1);
}

static void map_at(uint64_t addr, uint64_t len) {
	uint64_t a = addr & ~(pagesz - 1), e = (addr + len + pagesz - 1) & ~(pagesz - 1);
	if (mmap((void *)a, e - a, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON | MAP_FIXED, -1, 0) == MAP_FAILED) die("mmap of the program");
}

// A signal of a GOOS=godot program is a call of its handler (signals), on
// the thread's stack for signals (sigstack), with a record of the thread's
// registers that the handler changes as it likes and gives back (sigreturn).
// A fault of the program's code is one (kind 1, with the address), and an
// interrupt of a thread by another is one (kind 2).
void thimble_dispatch(void), thimble_sigreturn(void);
static uint64_t handler;                         // the program's
static uint64_t gadgets_lo, gadgets_hi;          // the gadgets' code
static uint64_t stream_lo, stream_hi, stream_end; // the program's stream, and the end of its side streams
static __thread struct ctx *self;

// deliver makes the signal of the thread whose host signal uc is of, which
// is at the program's pc with its registers its own.
static void deliver(ucontext_t *uc, struct ctx *c, uint64_t kind, uint64_t pc, uint64_t addr) {
	struct record *r = &c->record;
	for (int i = 0; i < 29; i++) r->x[i] = uc->uc_mcontext->__ss.__x[i];
	r->x[29] = uc->uc_mcontext->__ss.__fp;
	r->x[30] = uc->uc_mcontext->__ss.__lr;
	r->x[16] = c->g16, r->x[17] = c->g17, r->x[24] = c->g24, r->x[25] = c->g25;
	r->sp = uc->uc_mcontext->__ss.__sp;
	r->pc = pc, r->kind = kind, r->addr = addr;
	r->flags = uc->uc_mcontext->__ss.__cpsr & 0xf0000000;
	memcpy(r->v, uc->uc_mcontext->__ns.__v, sizeof r->v);
	c->insignal = 1;
	uc->uc_mcontext->__ss.__x[0] = (uint64_t)r;
	uc->uc_mcontext->__ss.__sp = c->sigstack;
	uc->uc_mcontext->__ss.__x[25] = handler * 4;
	uc->uc_mcontext->__ss.__pc = (uint64_t)thimble_dispatch;
}

static void on_fault(int sig, siginfo_t *info, void *uc_) {
	ucontext_t *uc = uc_;
	uint64_t at = uc->uc_mcontext->__ss.__pc, pos = uc->uc_mcontext->__ss.__x[25];
	struct ctx *c = self;
	if (handler && c && c->sigstack && !c->insignal && at >= gadgets_lo && at < gadgets_hi && (sig == SIGSEGV || sig == SIGBUS)) {
		// The instruction is the one before the stream's position whose
		// gadget the fault is in (a gadget can be of two instructions),
		// or the one that is run with other registers.
		uint64_t pc = 0;
		if (pos > stream_lo && pos <= stream_hi) {
			uint64_t best = ~0ull;
			for (uint64_t p = pos - 16; p >= stream_lo && p + 48 >= pos; p -= 16) {
				uint64_t g = *(uint64_t *)p;
				if (g <= at && at - g < best) best = at - g, pc = p / 4;
			}
		} else if (pos > stream_hi && pos <= stream_end) {
			pc = (c->side[8] - 16) / 4;
		}
		if (pc) {
			deliver(uc, c, 1, pc, (uint64_t)info->si_addr);
			return;
		}
	}
	char buf[256];
	int n = snprintf(buf, sizeof buf, "thimble: signal %d at program pc 0x%llx (address 0x%llx, lr 0x%llx)\n", sig,
		(unsigned long long)(uc->uc_mcontext->__ss.__x[25] / 4 - 4), (unsigned long long)(uintptr_t)info->si_addr,
		(unsigned long long)uc->uc_mcontext->__ss.__lr);
	write(2, buf, n);
	if (getenv("THIMBLE_DEBUG")) {
		// (What the program's stack has, for the addresses of its code there.)
		uint64_t *sp = (uint64_t *)uc->uc_mcontext->__ss.__sp;
		n = snprintf(buf, sizeof buf, "sp %p g 0x%llx incall %d host pc 0x%llx\n", (void *)sp, (unsigned long long)uc->uc_mcontext->__ss.__x[28], c ? (int)atomic_load(&c->incall) : -1, (unsigned long long)at);
		write(2, buf, n);
		Dl_info by;
		uint64_t lr = uc->uc_mcontext->__ss.__lr & 0x0000ffffffffffffull;
		n = snprintf(buf, sizeof buf, "host lr 0x%llx (%s) x0 0x%llx x1 0x%llx x16 0x%llx x17 0x%llx x25 0x%llx tid %lld\n", (unsigned long long)lr, dladdr((void *)lr, &by) && by.dli_sname ? by.dli_sname : "?",
			(unsigned long long)uc->uc_mcontext->__ss.__x[0], (unsigned long long)uc->uc_mcontext->__ss.__x[1], (unsigned long long)uc->uc_mcontext->__ss.__x[16], (unsigned long long)uc->uc_mcontext->__ss.__x[17], (unsigned long long)uc->uc_mcontext->__ss.__x[25], c ? (long long)c->tid : -1);
		write(2, buf, n);
		for (int i = 0; i < 0; i++) {
			n = snprintf(buf, sizeof buf, "%d: 0x%llx\n", i * 8, (unsigned long long)sp[i]);
			write(2, buf, n);
		}
	}
	_exit(128 + sig);
}

// An interrupt is the program's only where its registers are its own and
// its pc is known: as a gadget goes on to the next. Anywhere else it is
// answered as one that could not be made, and is sent again (interrupt).
static void on_interrupt(int sig, siginfo_t *info, void *uc_) {
	ucontext_t *uc = uc_;
	uint64_t at = uc->uc_mcontext->__ss.__pc, pos = uc->uc_mcontext->__ss.__x[25];
	struct ctx *c = self;
	if (!c) return;
	if (handler && c->sigstack && !c->insignal && !atomic_load(&c->incall) && at >= gadgets_lo && at < gadgets_hi && *(uint32_t *)at == 0xa8c14730 && pos >= stream_lo && pos < stream_hi) {
		deliver(uc, c, 2, pos / 4, 0);
		atomic_store(&c->answered, 1);
		return;
	}
	atomic_store(&c->answered, 2);
}

// A profile of the program (THIMBLE_PROFILE names the file it is written
// to as the process ends): every half millisecond of processor time, the
// program's pc and its link register where the thread is in a gadget, 1
// where it is in the engine for the program, 2 where it is in the engine
// otherwise, and 3 on a thread that the program is not on.
static struct { uint64_t pc, lr, callers[6]; } *profile;
static _Atomic uint64_t profiled;
#define PROFILE_MAX (1u << 21)
static void on_profile(int sig, siginfo_t *info, void *uc_) {
	ucontext_t *uc = uc_;
	uint64_t at = uc->uc_mcontext->__ss.__pc, pos = uc->uc_mcontext->__ss.__x[25];
	uint64_t i = atomic_fetch_add(&profiled, 1) % PROFILE_MAX;
	memset(&profile[i], 0, sizeof profile[i]);
	struct ctx *c = self;
	if (!c) { profile[i].pc = 3; return; }
	if (at >= gadgets_lo && at < gadgets_hi && pos >= stream_lo && pos < stream_hi) {
		profile[i].pc = pos / 4, profile[i].lr = uc->uc_mcontext->__ss.__lr;
		return;
	}
	if (at >= gadgets_lo && at < gadgets_hi && pos > stream_hi && pos <= stream_end) {
		// (An instruction that is run with other registers: where the
		// stream goes on after it.)
		profile[i].pc = (c->side[8] - 16) / 4 + 1, profile[i].lr = 0x51de;
		return;
	}
	profile[i].pc = atomic_load(&c->incall) ? 1 : 2;
	profile[i].lr = at;
	// (Who called it: the frames of C, as far as they are plainly frames.)
	uint64_t fp = uc->uc_mcontext->__ss.__fp, sp = uc->uc_mcontext->__ss.__sp;
	profile[i].callers[0] = uc->uc_mcontext->__ss.__lr;
	// (A function of the system's that is in a system call has no frame of
	// its own yet, and may be on the program's stack: its caller's frames
	// are searched for on the stack, as addresses of code.)
	if (fp <= sp || fp - sp >= (1 << 20)) {
		int n = 1;
		for (uint64_t *p = (uint64_t *)sp; n < 6 && p < (uint64_t *)sp + 96; p++) {
			uint64_t v = *p & 0x0000ffffffffffffull;
			if ((v >= gadgets_lo && v < gadgets_hi) || (v >> 32) == (at >> 32) || (v >> 28) == ((uint64_t)on_profile >> 28)) profile[i].callers[n++] = v;
		}
		return;
	}
	for (int n = 1; n < 6 && fp > sp && fp - sp < (1 << 20) && !(fp & 7); n++) {
		profile[i].callers[n] = ((uint64_t *)fp)[1];
		uint64_t next = ((uint64_t *)fp)[0];
		if (next <= fp) break;
		fp = next;
	}
}
static void profile_write(void) {
	const char *path = getenv("THIMBLE_PROFILE");
	if (!path || !profile) return;
	struct itimerval off = { { 0, 0 }, { 0, 0 } };
	setitimer(ITIMER_PROF, &off, NULL);
	signal(SIGPROF, SIG_IGN);
	FILE *f = fopen(path, "w");
	if (!f) return;
	uint64_t n = atomic_load(&profiled);
	if (n > PROFILE_MAX) n = PROFILE_MAX;
	for (uint64_t i = 0; i < n; i++) {
		Dl_info at;
		if (profile[i].pc <= 2 && dladdr((void *)profile[i].lr, &at) && at.dli_fname) {
			const char *file = strrchr(at.dli_fname, '/');
			fprintf(f, "%llx %s:%s", (unsigned long long)profile[i].pc, file ? file + 1 : at.dli_fname, at.dli_sname ? at.dli_sname : "?");
			for (int n = 0; n < 6 && profile[i].callers[n]; n++) {
				uint64_t pc = profile[i].callers[n] & 0x0000ffffffffffffull;
				if (pc >= gadgets_lo && pc < gadgets_hi) { fprintf(f, " <gadget"); continue; }
				if (dladdr((void *)pc, &at) && at.dli_sname) fprintf(f, " <%s", at.dli_sname); else fprintf(f, " <?");
			}
			fprintf(f, "\n");
			continue;
		}
		fprintf(f, "%llx %llx\n", (unsigned long long)profile[i].pc, (unsigned long long)profile[i].lr);
	}
	fclose(f);
}
static void profile_start(void) {
	if (!getenv("THIMBLE_PROFILE")) return;
	profile = calloc(PROFILE_MAX, sizeof *profile);
	struct sigaction sa = { .sa_sigaction = on_profile, .sa_flags = SA_SIGINFO | SA_ONSTACK | SA_RESTART };
	sigaction(SIGPROF, &sa, NULL);
	struct itimerval it = { { 0, 500 }, { 0, 500 } };
	setitimer(ITIMER_PROF, &it, NULL);
	atexit(profile_write);
}

static void fault_stack(void) {
	stack_t ss = { .ss_sp = malloc(1 << 16), .ss_size = 1 << 16 };
	sigaltstack(&ss, NULL);
}

static pthread_mutex_t threads_mu = PTHREAD_MUTEX_INITIALIZER;
static struct ctx *threads[4096]; // by their numbers, from 1000

static void thread_is(struct ctx *c) {
	self = c;
	c->thread = pthread_self();
	pthread_mutex_lock(&threads_mu);
	if (c->tid - 1000 < 4096) threads[c->tid - 1000] = c;
	pthread_mutex_unlock(&threads_mu);
}

static void *thread_main(void *c) {
	fault_stack();
	thread_is(c);
	thimble_enter(c);
}

static int64_t err(void) {
	switch (errno) {
	case EAGAIN: return -11;
	case ETIMEDOUT: return -110;
	case ENOSYS: return -38;
	default: return -errno;
	}
}

// The system of a GOOS=godot program: the functions that it calls by their
// numbers (see runtime/os_godot.go of the compiler).
// (A program in an engine does not end the engine as its main returns: the
// host has it wait there, see gdhost.inc.)
static void (*exiting)(int64_t code);
static void sys_exit(int64_t code) {
	if (exiting) exiting(code);
	_exit((int)code);
}
static int64_t sys_write(int64_t fd, const void *p, uint64_t n) {
	ssize_t r = write(fd == 1 ? 1 : 2, p, n);
	return r < 0 ? 0 : r;
}
static void *sys_map(void *addr, uint64_t n, uint64_t access) {
	void *p = mmap(addr, n, access ? PROT_READ | PROT_WRITE : PROT_NONE, MAP_PRIVATE | MAP_ANON, -1, 0);
	return p == MAP_FAILED ? NULL : p;
}
static void sys_unmap(void *addr, uint64_t n) { munmap(addr, n); }
static int64_t sys_protect(void *addr, uint64_t n, uint64_t access) {
	return mprotect(addr, n, access ? PROT_READ | PROT_WRITE : PROT_NONE);
}
static void sys_discard(void *addr, uint64_t n) { madvise(addr, n, MADV_FREE); }
// (CLOCK_MONOTONIC asks the system for the time it started at, each time: a
// system call. This clock is read with none.)
static int64_t sys_nanotime(void) { return (int64_t)clock_gettime_nsec_np(CLOCK_UPTIME_RAW); }
static int64_t sys_walltime(void) { return (int64_t)clock_gettime_nsec_np(CLOCK_REALTIME); }
static int64_t sys_thread(uint64_t pc, uint64_t sp, uint64_t arg) {
	struct ctx *n = calloc(1, sizeof *n);
	n->vpc = pc * 4;
	n->gsp = sp;
	n->x[0] = arg;
	n->tid = atomic_fetch_add(&tids, 1);
	pthread_attr_t attr;
	pthread_attr_init(&attr);
	pthread_attr_setstacksize(&attr, 1 << 20);
	pthread_attr_setdetachstate(&attr, PTHREAD_CREATE_DETACHED);
	pthread_t t;
	return pthread_create(&t, &attr, thread_main, n);
}
static void sys_threadexit(void) {
	pthread_mutex_lock(&threads_mu);
	if (self->tid - 1000 < 4096) threads[self->tid - 1000] = NULL;
	pthread_mutex_unlock(&threads_mu);
	pthread_exit(NULL);
}
static void sys_wait(void *addr, uint64_t value, int64_t ns) {
	if (ns < 0) os_sync_wait_on_address(addr, (uint32_t)value, 4, OS_SYNC_WAIT_ON_ADDRESS_NONE);
	else os_sync_wait_on_address_with_timeout(addr, (uint32_t)value, 4, OS_SYNC_WAIT_ON_ADDRESS_NONE, OS_CLOCK_MACH_ABSOLUTE_TIME, (uint64_t)ns);
}
static void sys_wake(void *addr, uint64_t n) {
	if (n == 1) os_sync_wake_by_address_any(addr, 4, OS_SYNC_WAKE_BY_ADDRESS_NONE);
	else os_sync_wake_by_address_all(addr, 4, OS_SYNC_WAKE_BY_ADDRESS_NONE);
}
static void sys_yield(void) { sched_yield(); }
static void sys_sleep(int64_t ns) {
	struct timespec ts = { ns / 1000000000, ns % 1000000000 };
	nanosleep(&ts, NULL);
}
static void sys_random(void *p, uint64_t n) { arc4random_buf(p, n); }
static int64_t sys_cpus(void) { return sysconf(_SC_NPROCESSORS_ONLN); }
static int64_t sys_pagesize(void) { return (int64_t)pagesz; }

static void sys_signals(uint64_t pc) { handler = pc; }
static void sys_sigstack(uint64_t top) { self->sigstack = top & ~15ull; }
static uint64_t sys_self(void) { return self->tid; }
// sys_interrupt is 1 if the thread has the signal, 0 if it could not be
// made (the thread is not in the program's code, or is no more), and 2 if
// the thread is in a function of the engine's that the program called
// (incall), which is the caller's to count as a system call now: at has
// the program's stack pointer and return address of the call, and the
// caller ends with sys_claimed.
uint64_t thimble_claims; // where a gadget goes on after a call that was claimed
// thimble_eager is not 0 when the program has every call of a function for
// it be a system call from its start (the program's execution trace has
// what a goroutine does on its own thread only): a gadget then goes on at
// thimble_eagers in place of the call, with the function's address kept
// (eagerfn), and the program makes the call from there (hosteager).
uint64_t thimble_eagers;
uint32_t thimble_eager;
static void sys_claims(uint64_t pc, uint64_t eager) { thimble_claims = pc * 4; thimble_eagers = eager * 4; }
static void sys_eager(uint64_t on) { thimble_eager = on != 0; }
static void sys_claimed(uint64_t tid) {
	pthread_mutex_lock(&threads_mu);
	struct ctx *c = tid - 1000 < 4096 ? threads[tid - 1000] : NULL;
	if (c) atomic_store(&c->incall, 3);
	pthread_mutex_unlock(&threads_mu);
}
// sys_claimdone is the thread's own, after a call that was claimed: the
// claim is over.
static void sys_claimdone(void) {
	while (atomic_load(&self->incall) != 3) sched_yield();
	atomic_store(&self->incall, 0);
}
static uint64_t sys_interrupt(uint64_t tid, uint64_t *at) {
	uint64_t made = 0;
	pthread_mutex_lock(&threads_mu);
	struct ctx *c = tid - 1000 < 4096 ? threads[tid - 1000] : NULL;
	for (int try = 0; c && c != self && try < 200 && !made; try++) {
		int in = 1;
		if (atomic_compare_exchange_strong(&c->incall, &in, 2)) {
			at[0] = c->callsp;
			at[1] = c->calllr;
			made = 2;
			break;
		}
		if (in != 0) break; // (claimed already)
		atomic_store(&c->answered, 0);
		if (pthread_kill(c->thread, SIGURG) != 0) break;
		int answer, waited = 0;
		while ((answer = atomic_load(&c->answered)) == 0 && waited++ < 100000) sched_yield();
		if (answer == 0) break; // (a thread that does not answer is not one to wait for)
		made = answer == 1;
		if (!made && try % 8 == 7) sched_yield();
	}
	pthread_mutex_unlock(&threads_mu);
	return made;
}

// thimble_call is the engine's call of a function of the program's (of
// its syscall.NewCallback) with a pointer, on any thread.
void thimble_callback(struct ctx *, uint64_t pos, uint64_t x0, uint64_t x1, uint64_t sp, uint64_t x2, uint64_t x3);
void thimble_callbackreturn(void);
static uint64_t callbacks;
static void fault_stack(void);
static void sys_callbacks(uint64_t pc) { callbacks = pc; }
static pthread_key_t thread_ends;
static void thread_end(void *arg) {
	struct ctx *c = arg;
	pthread_mutex_lock(&threads_mu);
	if (c->tid - 1000 < 4096) threads[c->tid - 1000] = NULL;
	pthread_mutex_unlock(&threads_mu);
	munmap((void *)(c->callstack + 1024 - (256 << 10)), 256 << 10);
	free(c);
}
static void thread_key(void) { pthread_key_create(&thread_ends, thread_end); }
void thimble_call(uint64_t fn, void *frame) {
	struct ctx *c = self;
	if (!c) {
		c = calloc(1, sizeof *c);
		c->tid = atomic_fetch_add(&tids, 1);
		size_t size = 256 << 10;
		char *stack = mmap(NULL, size, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0);
		if (stack == MAP_FAILED) die("mmap of a stack");
		c->callstack = (uint64_t)stack + size - 1024;
		fault_stack();
		thread_is(c);
		// The thread's end is the end of its state.
		static pthread_once_t once = PTHREAD_ONCE_INIT;
		pthread_once(&once, thread_key);
		pthread_setspecific(thread_ends, c);
	}
	// In a call by the program the stack is the program's to choose (see
	// callbackEntry of the runtime): it starts where the program is.
	// On a thread that is in a function of the engine's for the program,
	// the program's goroutine makes the call itself, on its stack, as one
	// that is running Go (1), which it first becomes again if it was made
	// one that is in a system call meanwhile (2); after it the thread is
	// as one that has just called the function (incall 1), with what a
	// claim reads of it as it was (the stack pointer is the one that the
	// program returned with: the stack may have moved).
	uint64_t mode = 0;
	if (c->x[28]) {
		int in = 1;
		if (atomic_compare_exchange_strong(&c->incall, &in, 0)) mode = 1;
		else {
			while (atomic_load(&c->incall) == 2) sched_yield();
			if (atomic_load(&c->incall) == 3) mode = getenv("THIMBLE_NOMODE2") ? 0 : 2;
		}
		if (!mode && getenv("THIMBLE_DEBUG")) fprintf(stderr, "thimble: a call of the program on a thread that is in none of the engine's (incall %d)\n", atomic_load(&c->incall));
	}
	uint64_t lr = c->calllr;
	thimble_callback(c, callbacks * 4, fn, (uint64_t)frame, c->x[28] ? c->gsp : c->callstack, mode, c->x[30]);
	if (mode) {
		c->callsp = c->gsp, c->calllr = lr;
		atomic_store(&c->incall, 1);
	}
}
static uint64_t sys_call(uint64_t n, uint64_t a1, uint64_t a2, uint64_t a3, uint64_t a4, uint64_t a5, uint64_t a6) {
	return ((uint64_t (*)(uint64_t, uint64_t, uint64_t, uint64_t, uint64_t, uint64_t))thimble_host[n & 0xffff])(a1, a2, a3, a4, a5, a6);
}

// The engine's functions of numbers, which a program has by their names
// in place of its own code for them.
// (By the names that graphics.gd's functions have in their //gd: comments,
// and how many numbers they are called with. An engine has all of them:
// see host/generate.py. These are the ones of the tests.)
struct math_pair { double a, b; };
static struct math_pair math_from_angle(double x) { return (struct math_pair){ cos(x), sin(x) }; }
#define THIMBLE_MATH_FUNCTIONS \
	{ "sin/1", (double (*)(double))sin }, { "cos/1", (double (*)(double))cos }, { "tan/1", (double (*)(double))tan }, \
	{ "asin/1", (double (*)(double))asin }, { "acos/1", (double (*)(double))acos }, { "atan/1", (double (*)(double))atan }, \
	{ "atan2/2", (double (*)(double, double))atan2 }, \
	{ "sinh/1", (double (*)(double))sinh }, { "cosh/1", (double (*)(double))cosh }, { "tanh/1", (double (*)(double))tanh }, \
	{ "asinh/1", (double (*)(double))asinh }, { "acosh/1", (double (*)(double))acosh }, { "atanh/1", (double (*)(double))atanh }, \
	{ "exp/1", (double (*)(double))exp }, { "log/1", (double (*)(double))log }, \
	{ "pow/2", (double (*)(double, double))pow }, { "fmod/2", (double (*)(double, double))fmod }, \
	{ "Vector2.from_angle/1", math_from_angle },

#ifdef THIMBLE_HOST
// (The host of a program in an engine: what the program has by name.)
#include THIMBLE_HOST
#else
// Functions of an engine's own, as a test (from 256).
static uint64_t test_add(uint64_t a, uint64_t b) { return a + b; }
static uint64_t test_calls(uint64_t fn, void *frame, uint64_t times) {
	for (uint64_t i = 0; i < times; i++) thimble_call(fn, frame);
	return times;
}
static uint64_t test_sum8(uint64_t a, uint64_t b, uint64_t c, uint64_t d, uint64_t e, uint64_t f, uint64_t g, uint64_t h) {
	return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h;
}
static uint64_t test_sum11(uint64_t a, uint64_t b, uint64_t c, uint64_t d, uint64_t e, uint64_t f, uint64_t g, uint64_t h, uint64_t i, uint64_t j, uint64_t k) {
	return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h + 9 * i + 10 * j + 11 * k;
}
static uint64_t test_sum16(const char *s, uint64_t n, uint64_t c, uint64_t d, uint64_t e, uint64_t f, uint64_t g, uint64_t h, uint64_t i, uint64_t j, uint64_t k, uint64_t l, uint64_t m, uint64_t o, uint64_t p, uint64_t q) {
	return s[0] + n + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h + 9 * i + 10 * j + 11 * k + 12 * l + 13 * m + 14 * o + 15 * p + 16 * q;
}
static float fake_x, fake_y;
static void fake_set_position(void *object, float x, float y) { fake_x = x; fake_y = y; }
struct fake_vector2 { float x, y; };
static struct fake_vector2 fake_get_position(void *object) { return (struct fake_vector2){ fake_x, fake_y }; }
static double fake_mixed(void *object, int64_t a, double x, int32_t b, float y) { return (double)a + x + b + y + (uintptr_t)object; }
static uint64_t test_method(uint64_t which) {
	void *methods[] = { fake_set_position, fake_get_position, fake_mixed };
	return (uint64_t)methods[which];
}
static uint64_t test_len(const char *s, uint64_t n) { return s ? n : 0; }
struct test_pair { uint64_t lo, hi; };
static struct test_pair test_pair(uint64_t a) { return (struct test_pair){ a, a * 2 }; }
static bool test_even(uint32_t a) { return a % 2 == 0; }
// A stand-in for the engine's gd.h, for the test of graphics.gd's adapter.
static struct { char name[64]; uint64_t handle; } fake_on[64];
static int fake_non;
static void fake_gd_on(const char *name, int64_t len, uint64_t handle) {
	if (fake_non < 64 && len < 64) { memcpy(fake_on[fake_non].name, name, len); fake_on[fake_non++].handle = handle; }
}
static uint64_t fake_handle(const char *name) {
	for (int i = 0; i < fake_non; i++) if (strcmp(fake_on[i].name, name) == 0) return fake_on[i].handle;
	fprintf(stderr, "thimble: the program has no %s\n", name);
	_exit(3);
}
static pthread_t fake_main;
static bool fake_thread_is_main(void) { return pthread_equal(pthread_self(), fake_main); }
static uint64_t fake_object_singleton(uint64_t name) { fake_main = pthread_self(); return 7; }
void thimble_call(uint64_t fn, void *frame);
static double fake_get_angle_to(void *object, float x, float y);
static int64_t fake_move(void *object, double delta, int64_t mode, void *other);
static int64_t fake_set_flags(void *object, uint64_t visible, int64_t layer, uint64_t index, uint64_t top);
static void fake_method_call(uint64_t method, uint64_t object, uint64_t shape, const void *args, void *result) {
	if (method == 5) { const uint8_t *b = args; int64_t layer, index; memcpy(&layer, b + 8, 8); memcpy(&index, b + 16, 8); int64_t r = fake_set_flags((void *)object, b[0], layer, (uint64_t)index, b[24]); memcpy(result, &r, 8); return; }
	if (method == 1) { const float *v = args; fake_set_position((void *)object, v[0], v[1]); return; }
	if (method == 2) { struct fake_vector2 v = fake_get_position((void *)object); memcpy(result, &v, sizeof v); return; }
	if (method == 3) { const float *v = args; double r = fake_get_angle_to((void *)object, v[0], v[1]); memcpy(result, &r, 8); return; }
	if (method == 4) { const uint64_t *w = args; double d; memcpy(&d, w, 8); int64_t r = fake_move((void *)object, d, (int64_t)w[1], (void *)w[2]); memcpy(result, &r, 8); return; }
	int64_t a = *(const int64_t *)args;
	if (a >= 0) {
		uint64_t frame[6] = { (uint64_t)a };
		thimble_call(fake_handle("gd_on_engine_init"), frame);
	}
	*(int64_t *)result = a * 2 + (int64_t)method;
}
static uint64_t fake_method_find(uint64_t class_name, uint64_t method, int64_t hash) { return (uint64_t)hash; }
static double fake_get_angle_to(void *object, float x, float y) { return (double)(x * 10 + y) + fake_x; }
static int64_t fake_move(void *object, double delta, int64_t mode, void *other) { return (int64_t)(delta * 2) + mode + (object == other); }
static int64_t fake_set_flags(void *object, uint64_t visible, int64_t layer, uint64_t index, uint64_t top) {
	if (visible > 1 || top > 1 || index > 65535 || layer < -128 || layer > 127) return -1;
	return (int64_t)visible * 1000000 + layer * 100000 + (int64_t)index * 10 + (int64_t)top;
}
static int fake_no_direct = -1;
static void fake_method_call(uint64_t method, uint64_t object, uint64_t shape, const void *args, void *result);
// (The stand-in's methods read their arguments where the first is: the
// program packs them as one struct, and so does thimble_direct_c.)
#define THIMBLE_PTRCALL(method, object, points, result) fake_method_call(method, object, 0, (points)[0], result)
#include "direct.inc"
static uint64_t fake_method_direct(void) {
	if (fake_no_direct < 0) fake_no_direct = getenv("THIMBLE_NO_DIRECT") != NULL;
	return fake_no_direct ? 0 : (uint64_t)thimble_direct;
}
// test_spin is busy for a time, and test_block waits for it.
static uint64_t test_spin(uint64_t ns) {
	struct timespec a, b;
	clock_gettime(CLOCK_MONOTONIC, &a);
	uint64_t n = 0;
	do { n++; clock_gettime(CLOCK_MONOTONIC, &b); } while ((uint64_t)(b.tv_sec - a.tv_sec) * 1000000000ull + b.tv_nsec - a.tv_nsec < ns);
	return n;
}
static uint64_t test_block(uint64_t ns) {
	struct timespec t = { ns / 1000000000ull, ns % 1000000000ull };
	nanosleep(&t, NULL);
	return ns;
}
// test_spincalls is busy, calls the program, and is busy again, times over.
static uint64_t test_spincalls(uint64_t fn, void *frame, uint64_t times, uint64_t ns) {
	for (uint64_t i = 0; i < times; i++) { test_spin(ns); thimble_call(fn, frame); }
	test_spin(ns);
	return times;
}
// test_readafter is busy, then reads what it was given.
static uint64_t test_readafter(const uint64_t *p, uint64_t ns) { test_spin(ns); return *p; }
struct test_thread { uint64_t fn; void *frame; uint64_t times; };
static void *test_thread_main(void *arg) {
	struct test_thread *t = arg;
	test_calls(t->fn, t->frame, t->times);
	return NULL;
}
static uint64_t test_thread(uint64_t fn, void *frame, uint64_t times) {
	struct test_thread t = { fn, frame, times };
	pthread_t th;
	if (pthread_create(&th, NULL, test_thread_main, &t) != 0) return 0;
	pthread_join(th, NULL);
	return times;
}

// The engine's functions that have names (a program's //gd:unsafe), and
// their numbers, from 256. Number 0 is of a function that the engine does
// not have: a program that calls it ends.
static struct { const char *name; void *fn; } named[] = {
	THIMBLE_MATH_FUNCTIONS
	{ "test_add", test_add }, { "test_readafter", test_readafter }, { "test_spin", test_spin }, { "test_block", test_block }, { "test_spincalls", test_spincalls }, { "gd_method_find", fake_method_find }, { "gd_method_direct", fake_method_direct }, { "gd_on", fake_gd_on }, { "gd_thread_is_main", fake_thread_is_main }, { "gd_object_singleton", fake_object_singleton }, { "gd_method_call", fake_method_call }, { "test_calls", test_calls }, { "test_thread", test_thread },
	{ "test_sum8", test_sum8 }, { "test_method", test_method }, { "test_sum11", test_sum11 }, { "test_sum16", test_sum16 }, { "test_len", test_len }, { "test_pair", test_pair }, { "test_even", test_even },
};
#endif

static uint64_t thimble_function(const char *name) {
	for (size_t i = 0; i < sizeof named / sizeof named[0]; i++) {
		if (strcmp(named[i].name, name) == 0) return 256 + i;
	}
	return 0;
}
static void missing(void) {
	fprintf(stderr, "thimble: the program called a function that the engine does not have\n");
	_exit(2);
}

static void sys_init(void) {
	void *sys[] = { sys_exit, sys_write, sys_map, sys_unmap, sys_protect, sys_discard, sys_nanotime, sys_walltime,
		sys_thread, sys_threadexit, sys_wait, sys_wake, sys_yield, sys_sleep, sys_random, sys_cpus, sys_pagesize };
	memcpy(&thimble_host[16], sys, sizeof sys);
	void *sig[] = { sys_signals, sys_sigstack, thimble_sigreturn, sys_self, sys_interrupt, sys_callbacks, thimble_callbackreturn, sys_call, sys_claims, sys_claimdone, sys_claimed, NULL, sys_eager };
	for (size_t i = 0; i < sizeof named / sizeof named[0]; i++) thimble_host[256 + i] = named[i].fn;
	thimble_host[0] = missing;
	memcpy(&thimble_host[33], sig, sizeof sig);
	struct sigaction sa = { .sa_sigaction = on_interrupt, .sa_flags = SA_SIGINFO | SA_ONSTACK | SA_RESTART };
	sigaction(SIGURG, &sa, NULL);
}

void thimble_syscall(struct ctx *c) {
	uint64_t *x = c->x;
	int64_t r = 0;
	switch (x[8]) {
	case 63:
		if ((int)x[0] == event_r && event_r >= 0) {
			char drain[64];
			r = read(event_r, drain, sizeof drain);
			if (r < 0) { r = err(); break; }
			*(uint64_t *)x[1] = (uint64_t)r;
			r = 8;
			break;
		}
		r = read((int)x[0], (void *)x[1], x[2]); if (r < 0) r = err(); break;
	case 64:
		if ((int)x[0] == event_r && event_r >= 0) {
			r = write(event_w, "x", 1);
			r = r < 0 && errno != EAGAIN ? err() : 8;
			break;
		}
		r = write((int)x[0], (void *)x[1], x[2]); if (r < 0) r = err(); break;
	case 19: { // eventfd2
		int fds[2];
		if (pipe(fds) < 0) { r = err(); break; }
		fcntl(fds[0], F_SETFL, O_NONBLOCK);
		fcntl(fds[1], F_SETFL, O_NONBLOCK);
		event_r = fds[0], event_w = fds[1];
		r = event_r;
		break;
	}
	case 20: r = 1000; break; // epoll_create1
	case 21: // epoll_ctl
		if ((int)x[2] == event_r && x[3]) event_data = *(uint64_t *)(x[3] + 8);
		break;
	case 22: { // epoll_pwait: only the event descriptor is watched
		struct pollfd pfd = { .fd = event_r, .events = POLLIN };
		int n = poll(&pfd, 1, (int)x[3]);
		if (n < 0) { r = err(); break; }
		if (n > 0) { *(uint32_t *)x[1] = 1; *(uint64_t *)(x[1] + 8) = event_data; }
		r = n;
		break;
	}
	case 56: r = -2; break; // openat
	case 57: r = 0; break; // close
	case 25: r = x[1] == 0 || x[1] == 1030 ? -22 : 0; break; // fcntl: descriptors are not duplicated (F_DUPFD), so they keep their numbers
	case 78: r = -2; break; // readlinkat
	case 93: pthread_exit(NULL);
	case 94: _exit((int)x[0]);
	case 98: { // futex
		void *addr = (void *)x[0];
		int op = (int)x[1] & 0x7f;
		if (op == 0) {
			int rc;
			if (x[3]) {
				struct timespec *ts = (void *)x[3];
				uint64_t ns = (uint64_t)ts->tv_sec * 1000000000ull + (uint64_t)ts->tv_nsec;
				rc = os_sync_wait_on_address_with_timeout(addr, (uint32_t)x[2], 4, OS_SYNC_WAIT_ON_ADDRESS_NONE, OS_CLOCK_MACH_ABSOLUTE_TIME, ns);
			} else {
				rc = os_sync_wait_on_address(addr, (uint32_t)x[2], 4, OS_SYNC_WAIT_ON_ADDRESS_NONE);
			}
			r = rc < 0 ? (errno == ETIMEDOUT ? -110 : errno == EINTR ? -4 : -11) : 0;
		} else if (op == 1) {
			if (x[2] == 1) os_sync_wake_by_address_any(addr, 4, OS_SYNC_WAKE_BY_ADDRESS_NONE);
			else os_sync_wake_by_address_all(addr, 4, OS_SYNC_WAKE_BY_ADDRESS_NONE);
			r = 1;
		} else {
			r = -38;
		}
		break;
	}
	case 101: nanosleep((void *)x[0], NULL); break;
	case 113: { // clock_gettime
		struct timespec ts;
		clock_gettime(x[0] == 0 ? CLOCK_REALTIME : CLOCK_MONOTONIC, &ts);
		memcpy((void *)x[1], &ts, sizeof ts);
		break;
	}
	case 123: { // sched_getaffinity
		long n = sysconf(_SC_NPROCESSORS_ONLN);
		if (n > 64) n = 64;
		memset((void *)x[2], 0, x[1]);
		*(uint64_t *)x[2] = n == 64 ? ~0ull : (1ull << n) - 1;
		r = 8;
		break;
	}
	case 124: sched_yield(); break;
	case 131: r = 0; break; // tgkill
	case 132: // sigaltstack
		if (x[1]) { memset((void *)x[1], 0, 24); *(int32_t *)(x[1] + 8) = 2; }
		break;
	case 134: if (x[2]) memset((void *)x[2], 0, 32); break; // rt_sigaction
	case 135: if (x[2]) memset((void *)x[2], 0, x[3]); break; // rt_sigprocmask
	case 167: r = -22; break; // prctl
	case 261: r = -38; break; // prlimit64
	case 172: r = getpid(); break;
	case 178: r = c->tid; break;
	case 215: r = munmap((void *)x[0], x[1]); if (r < 0) r = err(); break;
	case 220: { // clone: a thread that starts where this one is, on the stack given
		struct ctx *n = calloc(1, sizeof *n);
		*n = *c;
		n->x[0] = 0;
		n->gsp = x[1];
		n->tid = atomic_fetch_add(&tids, 1);
		pthread_attr_t attr;
		pthread_attr_init(&attr);
		pthread_attr_setstacksize(&attr, 1 << 20);
		pthread_attr_setdetachstate(&attr, PTHREAD_CREATE_DETACHED);
		pthread_t t;
		if (pthread_create(&t, &attr, thread_main, n) != 0) r = -11;
		else r = n->tid;
		break;
	}
	case 222: { // mmap
		int flags = MAP_PRIVATE;
		if (x[3] & 0x20) flags |= MAP_ANON;
		if (x[3] & 0x10) flags |= MAP_FIXED;
		void *p = mmap((void *)x[0], x[1], (int)x[2] & 3, flags, -1, 0);
		r = p == MAP_FAILED ? err() : (int64_t)p;
		break;
	}
	case 226: r = mprotect((void *)x[0], x[1], (int)x[2] & 3); if (r < 0) r = err(); break;
	case 233: // madvise: MADV_DONTNEED leaves zero pages behind on Linux
		if (x[2] == 4) mmap((void *)x[0], x[1], PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON | MAP_FIXED, -1, 0);
		break;
	case 278: arc4random_buf((void *)x[0], x[1]); r = x[1]; break;
	default:
		if (verbose) fprintf(stderr, "thimble: system call %llu is not answered\n", (unsigned long long)x[8]);
		r = -38;
	}
	x[0] = (uint64_t)r;
}

static uint64_t get64(FILE *f) {
	uint64_t v;
	if (fread(&v, 8, 1, f) != 1) { fprintf(stderr, "thimble: short program\n"); exit(1); }
	return v;
}

// thimble_load reads a program (argv[1]) and returns the state of its first
// thread, which thimble_enter starts.
static struct ctx *thimble_load(int argc, char **argv, char **envp) {
	if (argc < 2) { fprintf(stderr, "usage: thimble prog.thasm [arguments]\n"); exit(2); }
	verbose = getenv("THIMBLE_VERBOSE") != NULL;
	pagesz = (uint64_t)sysconf(_SC_PAGESIZE);
	FILE *f = fopen(argv[1], "rb");
	if (!f) die(argv[1]);
	char magic[8];
	if (fread(magic, 8, 1, f) != 1 || memcmp(magic, "THASM001", 8)) { fprintf(stderr, "thimble: not a thasm program\n"); exit(1); }
	uint64_t text = get64(f), textsize = get64(f), entry = get64(f), nslots = get64(f), nloads = get64(f);

	for (uint64_t i = 0; i < nloads; i++) {
		uint64_t addr = get64(f), memsz = get64(f), filesz = get64(f);
		// Sections can share a page: only map what is not mapped yet.
		static uint64_t mapped_to;
		uint64_t a = addr & ~(pagesz - 1), e = (addr + memsz + pagesz - 1) & ~(pagesz - 1);
		if (a < mapped_to) a = mapped_to;
		if (e > a) { map_at(a, e - a); mapped_to = e; }
		if (filesz && fread((void *)addr, filesz, 1, f) != 1) { fprintf(stderr, "thimble: short program\n"); exit(1); }
	}
	uint64_t *stream = (uint64_t *)(text * 4);
	// (The program's instructions, then the streams of those that are run
	// with other registers.)
	map_at(text * 4, nslots * 16);
	for (uint64_t i = 0; i < nslots; i++) {
		uint64_t g = get64(f);
		stream[2 * i] = (uint64_t)(g < thimble_ngadgets ? thimble_gadgets[g] : thimble_extra[g - thimble_ngadgets]);
		stream[2 * i + 1] = get64(f);
	}
	// The functions that the program calls by their names: a call's
	// operand is the function's number in the engine.
	sys_init();
	uint64_t nimports = get64(f);
	uint64_t *numbers = calloc(nimports + 1, sizeof *numbers);
	for (uint64_t i = 0; i < nimports; i++) {
		char name[256];
		uint64_t len = get64(f);
		if (len >= sizeof name || fread(name, 1, len, f) != len) { fprintf(stderr, "thimble: short program\n"); exit(1); }
		name[len] = 0;
		numbers[i] = thimble_function(name);
		if (!numbers[i] && verbose) fprintf(stderr, "thimble: the engine has no function %s\n", name);
	}
	uint64_t ncalls = get64(f);
	for (uint64_t i = 0; i < ncalls; i++) {
		uint64_t slot = get64(f), index = get64(f);
		if (slot < nslots && index < nimports) stream[2 * slot + 1] = numbers[index];
	}
	free(numbers);
	fclose(f);

	// The program's first stack: argc, argv, envp and the auxiliary vector.
	uint64_t stacksize = 8 << 20;
	char *stack = mmap(NULL, stacksize, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0);
	if (stack == MAP_FAILED) die("mmap of the stack");
	char *top = stack + stacksize;
	int gargc = argc - 1, envc = 0;
	const char *env[64];
	int godebug = 0;
	for (char **e = envp; *e && envc < 60; e++) {
#ifdef THIMBLE_HOST
		int passed = 1; // (a program in an engine has the engine's environment)
#else
		int passed = strncmp(*e, "GO", 2) == 0;
#endif
		if (passed) { env[envc++] = *e; if (strncmp(*e, "GODEBUG=", 8) == 0) godebug = 1; }
	}
	if (!godebug) env[envc++] = "GODEBUG=asyncpreemptoff=1";
	uint64_t gargv[64], genv[64];
	for (int i = 0; i < gargc && i < 60; i++) { size_t n = strlen(argv[i + 1]) + 1; top -= n; memcpy(top, argv[i + 1], n); gargv[i] = (uint64_t)top; }
	for (int i = 0; i < envc; i++) { size_t n = strlen(env[i]) + 1; top -= n; memcpy(top, env[i], n); genv[i] = (uint64_t)top; }
	top -= 16;
	arc4random_buf(top, 16);
	uint64_t random = (uint64_t)top;
	uint64_t aux[] = { 6, pagesz, 16, 1 | 2 | 1 << 8, 25, random, 0, 0 };
	int words = 1 + gargc + 1 + envc + 1 + (int)(sizeof aux / 8);
	uint64_t *sp = (uint64_t *)(((uint64_t)top - (uint64_t)words * 8) & ~15ull);
	uint64_t *p = sp;
	*p++ = (uint64_t)gargc;
	for (int i = 0; i < gargc; i++) *p++ = gargv[i];
	*p++ = 0;
	for (int i = 0; i < envc; i++) *p++ = genv[i];
	*p++ = 0;
	memcpy(p, aux, sizeof aux);

	struct sigaction sa = { .sa_sigaction = on_fault, .sa_flags = SA_SIGINFO | SA_ONSTACK };
	sigaction(SIGSEGV, &sa, NULL);
	sigaction(SIGBUS, &sa, NULL);
	sigaction(SIGILL, &sa, NULL);
	sigaction(SIGTRAP, &sa, NULL);
	fault_stack();

	gadgets_lo = ~0ull;
	for (uint64_t i = 0; i < nslots; i++) {
		uint64_t g = stream[2 * i];
		if (g < gadgets_lo) gadgets_lo = g;
		if (g + 1024 > gadgets_hi) gadgets_hi = g + 1024;
	}
	stream_lo = text * 4, stream_hi = text * 4 + textsize * 4, stream_end = text * 4 + nslots * 16;
	struct ctx *c = calloc(1, sizeof *c);
	c->vpc = entry * 4;
	c->gsp = (uint64_t)sp;
	c->tid = atomic_fetch_add(&tids, 1);
	thread_is(c);
	profile_start();
	return c;
}

#ifndef THIMBLE_HOST
int main(int argc, char **argv, char **envp) {
	thimble_enter(thimble_load(argc, argv, envp));
}
#endif

