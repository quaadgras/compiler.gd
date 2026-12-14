// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// The host of a GOOS=godot program of a machine's own instructions in the
// Godot engine, as a GDExtension library: this file, compiled with
// graphics.gd's gd.h and gd.c beside it (-I), is linked with the
// program's object into a library that the engine loads (its entry is
// gdhost_extension_init), with gohost.cpp, which is what the program has
// of a system (gohost.h). An engine that has the program linked into
// itself has the same.
//
// The program calls gd.h's functions by their names, which are this
// library's, and the engine calls the program through the header's
// callbacks, each with the number that the program gave for it (gd_on).
//
// The program's main is a thread of the engine's main thread: it runs on a
// stack of its own until it waits for the engine (thimble_ready, which is
// its startup.LoadingScene, and thimble_yield, its startup.Scene), where
// the engine goes on, and the engine has it go on when what it waits for
// is there. What the engine calls of the program meanwhile is called on
// the engine's stack. (The names are those of the host of a GOARCH=thasm
// program, misc/thimble/host/gdhost.inc, which a program is written for.)

#include "gohost.h"

#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define GD_CALLBACK(result, name, params) static result name params
#include "gd.h"
// The calls that the program buffered in a callback are made as it
// returns (gd_ring_adopt, below).
static void gdhost_ring_drain(void);
#define thimble_call(handle, frame) (go_callback((uintptr_t)(handle), (frame)), gdhost_ring_drain())
#include "../thimble/host/gdhost.gen.inc"

// A frame's notifications of every node are not the program's, as with cgo.
#define GD_SKIP_NOTIFICATION(what) ((what) == 16 || (what) == 17 || (what) == 25 || (what) == 26)
// The engine's call of a virtual function is of the program's own entry for
// it, where it has given one (gd_virtual_entry, below), with the engine's
// arguments as they are: an entry that is not by go_callback, which calls
// the stock one (gd_virtual_stock) where it cannot be used. A function that
// the program has by its name (the id's low bit) is called the stock way.
static void *gdhost_virtual_entry;
#define GD_VIRTUAL_CALL(instance, name, function, args, result) do { \
	if (gdhost_virtual_entry && !((uintptr_t)(function) & 1)) { \
		((void (*)(GDExtensionClassInstancePtr, GDExtensionConstStringNamePtr, void *, const GDExtensionConstTypePtr *, GDExtensionTypePtr))gdhost_virtual_entry)(instance, name, function, args, result); \
		gdhost_ring_drain(); \
	} else gd_stock_instance_virtual_call(instance, name, function, args, result); \
} while (0)
#include "gd.c"

void *gd_virtual_stock(void) { return (void *)gd_stock_instance_virtual_call; }
void gd_virtual_entry(void *entry) { gdhost_virtual_entry = entry; }

// gd_on has the engine call the program, by the handle, for the callback
// of gd.h that has the name.
void gd_on(const char *name, int64_t size, uint64_t handle) {
	for (size_t i = 0; i < sizeof thimble_callback_names / sizeof thimble_callback_names[0]; i++) {
		if (strlen(thimble_callback_names[i]) == (size_t)size && memcmp(thimble_callback_names[i], name, (size_t)size) == 0) {
			thimble_callback_handles[i] = handle;
			return;
		}
	}
	fprintf(stderr, "gdhost: the engine has no callback %.*s\n", (int)size, name);
}

// gd_object_set_instance_id is gd_object_set_instance for a program that
// keeps its own instance ids: the id is also the object's association, with
// no callbacks, which is how the instance of an object is found again.
static GDExtensionInstanceBindingCallbacks gdhost_no_association_callbacks;
void gd_object_set_instance_id(uint64_t object, uint64_t class_name, uint64_t instance) {
	gd_string_name name = { (uintptr_t)class_name };
	gde_object_set_instance((GDExtensionObjectPtr)object, (GDExtensionConstStringNamePtr)&name, (GDExtensionClassInstancePtr)instance);
	gde_object_set_instance_binding((GDExtensionObjectPtr)object, gd_library, (void *)instance, &gdhost_no_association_callbacks);
}

// The main thread's ring of buffered method calls (graphics.gd's
// internal/ring: Entry and Ring), which the program fills without leaving
// Go. gd_ring_flush makes a run of them; gd_ring_adopt gives the ring to
// this side, which then makes what is pending as each callback on the
// adopting thread returns, by the protocol of the ring's own Flush (a
// batch is claimed before it is run: a call in it can call the program,
// which buffers more).
typedef struct {
	uintptr_t object, method;
	uint64_t shape;
	uint8_t args[256];
	uint8_t result[64];
	uint16_t refs[16];
	uintptr_t owner, pc;
} gdhost_ring_entry;
typedef struct {
	uint32_t head, tail, floor, depth;
	gdhost_ring_entry entries[256];
} gdhost_ring;
void gd_ring_flush(void *entries, uint32_t tail, uint32_t head) {
	gdhost_ring_entry *ring = entries;
	for (uint32_t i = tail; i != head; i++) {
		gdhost_ring_entry *e = &ring[i & 0xFF];
		const void *points[16];
		gd_frame(1, points, e->shape, e->args, NULL);
		if (e->shape & 0xF) memset(e->result, 0, sizeof e->result);
		gde_object_method_bind_ptrcall((GDExtensionMethodBindPtr)e->method, (GDExtensionObjectPtr)e->object, (const GDExtensionConstTypePtr *)points, (GDExtensionTypePtr)e->result);
	}
}
static gdhost_ring *gdhost_ring_main;
static _Thread_local bool gdhost_ring_owner;
void gd_ring_adopt(void *ring) {
	gdhost_ring_main = ring;
	gdhost_ring_owner = true;
}
static void gdhost_ring_drain(void) {
	gdhost_ring *r = gdhost_ring_main;
	if (!gdhost_ring_owner) return;
	while (r->head != r->tail) {
		uint32_t tail = r->tail, head = r->head;
		r->tail = head;
		r->depth++;
		gd_ring_flush(r->entries, tail, head);
		r->depth--;
		if (r->depth == 0) {
			r->floor = r->tail;
		} else if (r->head == r->tail) {
			r->head = tail;
			r->tail = tail;
		}
	}
}

// A method is not called with its arguments in registers here (that is
// for GOARCH=thasm): the program calls it as gd.h has it.
uint64_t gd_method_direct(void) { return 0; }

// The two stacks of the engine's main thread: gdhost_switch(from, to)
// keeps what C has a function keep, with where the stack is, in from, and
// goes on with what to has.
struct gdhost_stack { void *sp; };
void gdhost_switch(struct gdhost_stack *from, struct gdhost_stack *to);
#if defined(__x86_64__) && defined(_WIN32)
// (Microsoft's convention: what a function keeps is more, and the system
// knows where a thread's stack is, in the thread's block, which is kept
// with it: the stack's two ends and the one that it is freed from.)
__asm__(
	".text\n"
	".globl gdhost_switch\n"
	".def gdhost_switch; .scl 2; .type 32; .endef\n"
	"gdhost_switch:\n"
	"	pushq %rbp\n	pushq %rbx\n	pushq %rdi\n	pushq %rsi\n	pushq %r12\n	pushq %r13\n	pushq %r14\n	pushq %r15\n"
	"	subq $184, %rsp\n"
	"	movups %xmm6, 0(%rsp)\n	movups %xmm7, 16(%rsp)\n	movups %xmm8, 32(%rsp)\n	movups %xmm9, 48(%rsp)\n	movups %xmm10, 64(%rsp)\n"
	"	movups %xmm11, 80(%rsp)\n	movups %xmm12, 96(%rsp)\n	movups %xmm13, 112(%rsp)\n	movups %xmm14, 128(%rsp)\n	movups %xmm15, 144(%rsp)\n"
	"	movq %gs:0x08, %rax\n	movq %rax, 160(%rsp)\n"
	"	movq %gs:0x10, %rax\n	movq %rax, 168(%rsp)\n"
	"	movq %gs:0x1478, %rax\n	movq %rax, 176(%rsp)\n"
	"	movq %rsp, (%rcx)\n"
	"	movq (%rdx), %rsp\n"
	"	movq 160(%rsp), %rax\n	movq %rax, %gs:0x08\n"
	"	movq 168(%rsp), %rax\n	movq %rax, %gs:0x10\n"
	"	movq 176(%rsp), %rax\n	movq %rax, %gs:0x1478\n"
	"	movups 0(%rsp), %xmm6\n	movups 16(%rsp), %xmm7\n	movups 32(%rsp), %xmm8\n	movups 48(%rsp), %xmm9\n	movups 64(%rsp), %xmm10\n"
	"	movups 80(%rsp), %xmm11\n	movups 96(%rsp), %xmm12\n	movups 112(%rsp), %xmm13\n	movups 128(%rsp), %xmm14\n	movups 144(%rsp), %xmm15\n"
	"	addq $184, %rsp\n"
	"	popq %r15\n	popq %r14\n	popq %r13\n	popq %r12\n	popq %rsi\n	popq %rdi\n	popq %rbx\n	popq %rbp\n"
	"	ret\n");
#define GDHOST_SAVED 31
#define GDHOST_ENTRY 31
// (Where the ends of the stack are among what is kept, and the words above
// where the function starts: the 32 bytes that are a called function's,
// with the stack as a call leaves it.)
#define GDHOST_STACK_ENDS 20
#define GDHOST_ABOVE 5
#elif defined(__x86_64__)
__asm__(
	".text\n"
	".type gdhost_switch,@function\n"
	"gdhost_switch:\n"
	"	pushq %rbp\n	pushq %rbx\n	pushq %r12\n	pushq %r13\n	pushq %r14\n	pushq %r15\n"
	"	movq %rsp, (%rdi)\n"
	"	movq (%rsi), %rsp\n"
	"	popq %r15\n	popq %r14\n	popq %r13\n	popq %r12\n	popq %rbx\n	popq %rbp\n"
	"	ret\n");
#define GDHOST_SAVED 6
#define GDHOST_ENTRY 6
#elif defined(__aarch64__)
__asm__(
	".text\n"
	".type gdhost_switch,%function\n"
	"gdhost_switch:\n"
	"	sub sp, sp, #160\n"
	"	stp x19, x20, [sp, #0]\n	stp x21, x22, [sp, #16]\n	stp x23, x24, [sp, #32]\n"
	"	stp x25, x26, [sp, #48]\n	stp x27, x28, [sp, #64]\n	stp x29, x30, [sp, #80]\n"
	"	stp d8, d9, [sp, #96]\n	stp d10, d11, [sp, #112]\n	stp d12, d13, [sp, #128]\n	stp d14, d15, [sp, #144]\n"
	"	mov x9, sp\n	str x9, [x0]\n"
	"	ldr x9, [x1]\n	mov sp, x9\n"
	"	ldp x19, x20, [sp, #0]\n	ldp x21, x22, [sp, #16]\n	ldp x23, x24, [sp, #32]\n"
	"	ldp x25, x26, [sp, #48]\n	ldp x27, x28, [sp, #64]\n	ldp x29, x30, [sp, #80]\n"
	"	ldp d8, d9, [sp, #96]\n	ldp d10, d11, [sp, #112]\n	ldp d12, d13, [sp, #128]\n	ldp d14, d15, [sp, #144]\n"
	"	add sp, sp, #160\n"
	"	ret\n");
#define GDHOST_SAVED 20
#define GDHOST_ENTRY 11
#else
#error "gdhost.c: gdhost_switch is not written for this machine"
#endif
#ifndef GDHOST_ABOVE
#define GDHOST_ABOVE 2
#endif

static struct gdhost_stack gdhost_engine_stack, gdhost_main_stack;
static bool gdhost_started, gdhost_serving, gdhost_first_frame, gdhost_exiting;
static gd_init_level gdhost_levels[8];
static int gdhost_level_count;

static void gdhost_park(void) { gdhost_switch(&gdhost_main_stack, &gdhost_engine_stack); }
static void gdhost_resume(void) { gdhost_switch(&gdhost_engine_stack, &gdhost_main_stack); }

// thimble_ready is called by the program once its classes are queued: the
// levels that the engine has reached are replayed to it, which registers
// them. Its main is promised a running engine from here, which a game has
// at its first frame.
void thimble_ready(void) {
	gdhost_serving = true;
	for (int i = 0; i < gdhost_level_count; i++) thimble_forward_gd_on_engine_init(gdhost_levels[i]);
	while (!gdhost_first_frame && !gdhost_exiting) gdhost_park();
}

// thimble_yield is where the program's main waits for the engine to shut
// down (1): the engine runs the frames.
uint32_t thimble_yield(void) {
	while (!gdhost_exiting) gdhost_park();
	return 1;
}

// The program's main has returned as the engine shuts down: the engine goes
// on with that, and the program's threads end with the process.
static void gdhost_exit(uintptr_t code) {
	if (!gdhost_exiting || code != 0) return;
	// (Nothing of the program's is called from here on.)
	memset(thimble_callback_handles, 0, sizeof thimble_callback_handles);
	for (;;) gdhost_park();
}

static void gdhost_main(void) {
	go_main();
}

// The bytes that cannot be guessed are the engine's (its OS.get_entropy),
// which every system that it is ported to has a source of.
static bool gdhost_entropy(void *p, uintptr_t n) {
	static gd_string_name os, get_entropy, size_of;
	if (!os.opaque) {
		get_entropy = gd_string_intern(GD_LATIN1, "get_entropy", 11);
		size_of = gd_string_intern(GD_LATIN1, "size", 4);
		os = gd_string_intern(GD_LATIN1, "OS", 2);
	}
	gd_object singleton = gd_object_singleton(os);
	if (!singleton.opaque) return false;
	gd_variant self = {0}, size = {0}, bytes = {0}, length = {0};
	gd_call_error err = {0};
	int64_t count = (int64_t)n;
	gd_variant_from(GD_TYPE_OBJECT, &singleton, &self);
	gd_variant_from(GD_TYPE_INT, &count, &size);
	gd_variant_call(self.word[0], self.word[1], self.word[2], get_entropy, 1, &size, &bytes, &err);
	bool ok = false;
	if (err.code == 0 && gd_variant_type(bytes.word[0], bytes.word[1], bytes.word[2]) == GD_TYPE_PACKED_BYTE_ARRAY) {
		uintptr_t array[2] = {0};
		gd_variant_into(GD_TYPE_PACKED_BYTE_ARRAY, bytes.word[0], bytes.word[1], bytes.word[2], array);
		int64_t has = 0;
		gd_variant_call(bytes.word[0], bytes.word[1], bytes.word[2], size_of, 0, NULL, &length, &err);
		gd_variant_into(GD_TYPE_INT, length.word[0], length.word[1], length.word[2], &has);
		const void *data = has == count ? (const void *)gd_packed_array_data(GD_TYPE_PACKED_BYTE_ARRAY, array[0], array[1], 0) : NULL;
		if (data && n > 0) {
			memcpy(p, data, n);
			ok = true;
		}
		gd_builtin_free(GD_TYPE_PACKED_BYTE_ARRAY, array);
	}
	gd_variant_free(bytes.word[0], bytes.word[1], bytes.word[2]);
	gd_variant_free(self.word[0], self.word[1], self.word[2]);
	return ok;
}

static void gdhost_start(void) {
	size_t size = 16 << 20;
	char *stack = calloc(1, size);
	if (!stack) abort();
	gohost_exiting = gdhost_exit;
	gohost_entropy = gdhost_entropy;
	// (As gdhost_switch leaves a stack: what it keeps, and where it
	// returns to, with the stack as a function has it when it is called.)
	uint64_t *sp = (uint64_t *)(stack + size) - GDHOST_ABOVE - GDHOST_SAVED - 1;
	memset(sp, 0, (GDHOST_SAVED + 1 + GDHOST_ABOVE) * 8);
	sp[GDHOST_ENTRY] = (uint64_t)gdhost_main;
#ifdef GDHOST_STACK_ENDS
	sp[GDHOST_STACK_ENDS] = (uint64_t)(stack + size);
	sp[GDHOST_STACK_ENDS + 1] = (uint64_t)stack;
	sp[GDHOST_STACK_ENDS + 2] = (uint64_t)stack;
#endif
	gdhost_main_stack.sp = sp;
	gdhost_started = true;
	gdhost_resume();
}

static void gd_on_engine_init(gd_init_level level) {
	if (gdhost_serving) {
		thimble_forward_gd_on_engine_init(level);
		return;
	}
	if (gdhost_level_count < 8) gdhost_levels[gdhost_level_count++] = level;
	// The scene level is where a program's main expects to be past
	// startup.LoadingScene: the engine's classes exist.
	if (level == GD_INIT_SCENE && !gdhost_started) gdhost_start();
}

static void gd_on_first_frame(void) {
	thimble_forward_gd_on_first_frame();
	gdhost_first_frame = true;
	gdhost_resume(); // a game's main goes on from startup.LoadingScene
}

static void gd_on_engine_exit(gd_init_level level) {
	thimble_forward_gd_on_engine_exit(level);
	if (level == GD_INIT_SCENE) {
		// The program's main comes back from startup.Scene and ends.
		gdhost_exiting = true;
		gdhost_resume();
	}
}

__attribute__((visibility("default"))) uint8_t gdhost_extension_init(void *get_proc_address, void *library, void *initialization) {
	return gd_extension_init(get_proc_address, library, initialization);
}
