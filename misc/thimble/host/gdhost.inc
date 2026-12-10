// The host of a program in the Godot engine, as a GDExtension library: the
// engine loads this library, which has gd.h (gd.c, of graphics.gd) for the
// program and runs the program (THIMBLE_PROGRAM, a .thasm file) with it.
// It is included by thimble.c (THIMBLE_HOST), where the program's calls of
// the engine's functions by their names are looked up (named).
//
// The program's main is a thread of the engine's main thread: it runs on a
// stack of its own until it waits for the engine (thimble_ready, which is
// its startup.LoadingScene, and thimble_yield, its startup.Scene), where
// the engine goes on, and the engine has it go on when what it waits for
// is there. What the engine calls of the program meanwhile is called on
// the engine's stack, as a call of the program by a function that the
// program is in (thimble_call).

#define GD_API static
#define GD_CALLBACK(result, name, params) static result name params
#include "gd.h"
#include "gdhost.gen.inc"

// A frame's notifications of every node are not the program's, as with cgo.
#define GD_SKIP_NOTIFICATION(what) ((what) == 16 || (what) == 17 || (what) == 25 || (what) == 26)
#include "gd.c"

// gd_on has the engine call the program, by the handle, for the callback
// of gd.h that has the name.
static void thimble_gd_on(const char *name, int64_t size, uint64_t handle) {
	for (size_t i = 0; i < sizeof thimble_callback_names / sizeof thimble_callback_names[0]; i++) {
		if (strlen(thimble_callback_names[i]) == (size_t)size && memcmp(thimble_callback_names[i], name, (size_t)size) == 0) {
			thimble_callback_handles[i] = handle;
			return;
		}
	}
	fprintf(stderr, "thimble: the engine has no callback %.*s\n", (int)size, name);
}

// gd_object_set_instance_id is gd_object_set_instance for a program that
// keeps its own instance ids: the id is also the object's association, with
// no callbacks, which is how the instance of an object is found again.
static GDExtensionInstanceBindingCallbacks thimble_no_association_callbacks;
static void thimble_gd_object_set_instance_id(uint64_t object, uint64_t class_name, uint64_t instance) {
	gd_string_name name = { (uintptr_t)class_name };
	gde_object_set_instance((GDExtensionObjectPtr)object, (GDExtensionConstStringNamePtr)&name, (GDExtensionClassInstancePtr)instance);
	gde_object_set_instance_binding((GDExtensionObjectPtr)object, gd_library, (void *)instance, &thimble_no_association_callbacks);
}

// A method with its arguments in registers.
#define THIMBLE_PTRCALL(method, object, points, result) \
	gde_object_method_bind_ptrcall((GDExtensionMethodBindPtr)(method), (GDExtensionObjectPtr)(object), (const GDExtensionConstTypePtr *)(points), (GDExtensionTypePtr)(result))
#include "direct.inc"
static uint64_t thimble_gd_method_direct(void) {
	return getenv("THIMBLE_NO_DIRECT") ? 0 : (uint64_t)thimble_direct;
}

// The program's main, and the engine.
static struct ctx *thimble_load(const void *data, uint64_t size, int argc, char **argv, char **envp);
static char thimble_error[256];
struct thimble_stack { void *sp; };
void thimble_switch(struct thimble_stack *from, struct thimble_stack *to);
static struct thimble_stack thimble_engine_stack, thimble_main_stack;
static struct ctx *thimble_program;
static bool thimble_started, thimble_serving, thimble_first_frame, thimble_exiting;
static gd_init_level thimble_levels[8];
static int thimble_level_count;

static void thimble_park(void) { thimble_switch(&thimble_main_stack, &thimble_engine_stack); }
static void thimble_resume(void) { thimble_switch(&thimble_engine_stack, &thimble_main_stack); }

// thimble_ready is called by the program once its classes are queued: the
// levels that the engine has reached are replayed to it, which registers
// them. Its main is promised a running engine from here, which a game has
// at its first frame.
static void thimble_ready(void) {
	thimble_serving = true;
	for (int i = 0; i < thimble_level_count; i++) thimble_forward_gd_on_engine_init(thimble_levels[i]);
	while (!thimble_first_frame && !thimble_exiting) thimble_park();
}

// thimble_yield is where the program's main waits for the engine to shut
// down (1): the engine runs the frames.
static uint32_t thimble_yield(void) {
	while (!thimble_exiting) thimble_park();
	return 1;
}

// The program's main has returned as the engine shuts down: the engine goes
// on with that, and the program's threads end with the process.
static void thimble_exit(int64_t code) {
	if (!thimble_exiting || code != 0) return;
	profile_write();
	// (Nothing of the program's is called from here on.)
	memset(thimble_callback_handles, 0, sizeof thimble_callback_handles);
	for (;;) thimble_park();
}

static void thimble_main(void) {
	thimble_enter(thimble_program);
}

// The program is what the engine gives (thimble_open, of an engine that
// loads a .thasm file as an extension's library) or else the file that
// THIMBLE_PROGRAM names (library.thasm), for this as a library of its own.
static const void *thimble_data;
static uint64_t thimble_size;
static const char *thimble_name = "library.thasm";

// thimble_open has the program be the size bytes at data, which are kept:
// NULL, or what is wrong with it (it is not this engine's).
__attribute__((visibility("default"))) const char *thimble_open(const char *name, const void *data, uint64_t size) {
	if (thimble_data || thimble_started) return "the engine already has a thasm program: it runs one";
	if (size < 24 || memcmp(data, "THASM003", 8)) return "not a thasm program of this engine's version";
	uint64_t id[2];
	memcpy(id, (const char *)data + 8, 16);
	if (!(id[0] | id[1])) return "the program has gadgets of its own: it is not one that is loaded as a file";
	if (id[0] != thimble_set_id[0] || id[1] != thimble_set_id[1])
		return "the program is translated for another set of gadgets than the engine's (it is of another version of the engine)";
	thimble_data = data, thimble_size = size, thimble_name = name;
	return NULL;
}

static void thimble_start(void) {
	extern char **environ;
	if (!thimble_data) {
		const char *path = getenv("THIMBLE_PROGRAM");
		if (path) thimble_name = path;
		FILE *f = fopen(thimble_name, "rb");
		if (!f) die(thimble_name);
		fseek(f, 0, SEEK_END);
		long size = ftell(f);
		rewind(f);
		void *data = malloc((size_t)size);
		if (fread(data, 1, (size_t)size, f) != (size_t)size) die(thimble_name);
		fclose(f);
		thimble_data = data, thimble_size = (uint64_t)size;
	}
	char *argv[] = { (char *)thimble_name, NULL };
	thimble_program = thimble_load(thimble_data, thimble_size, 1, argv, environ);
	if (!thimble_program) {
		fprintf(stderr, "thimble: %s: %s\n", thimble_name, thimble_error);
		return;
	}
	exiting = thimble_exit;
	size_t size = 16 << 20;
	char *stack = mmap(NULL, size, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0);
	if (stack == MAP_FAILED) die("mmap of the program's stack");
	uint64_t *sp = (uint64_t *)(stack + size) - 20;
	memset(sp, 0, 160);
	sp[11] = (uint64_t)thimble_main; // x30
	thimble_main_stack.sp = sp;
	thimble_started = true;
	thimble_resume();
}

static void gd_on_engine_init(gd_init_level level) {
	if (thimble_serving) {
		thimble_forward_gd_on_engine_init(level);
		return;
	}
	if (thimble_level_count < 8) thimble_levels[thimble_level_count++] = level;
	// The scene level is where a program's main expects to be past
	// startup.LoadingScene: the engine's classes exist.
	if (level == GD_INIT_SCENE && !thimble_started) thimble_start();
}

static void gd_on_first_frame(void) {
	thimble_forward_gd_on_first_frame();
	thimble_first_frame = true;
	thimble_resume(); // a game's main goes on from startup.LoadingScene
}

static void gd_on_engine_exit(gd_init_level level) {
	thimble_forward_gd_on_engine_exit(level);
	if (level == GD_INIT_SCENE) {
		// The program's main comes back from startup.Scene and ends.
		thimble_exiting = true;
		thimble_resume();
		profile_write();
	}
}

__attribute__((visibility("default"))) uint8_t thimble_extension_init(void *get_proc_address, void *library, void *initialization) {
	verbose = getenv("THIMBLE_VERBOSE") != NULL;
	return gd_extension_init(get_proc_address, library, initialization);
}

static struct { const char *name; void *fn; } named[] = {
	THIMBLE_GD_FUNCTIONS
	THIMBLE_ENGINE_FUNCTIONS
	{ "gd_on", thimble_gd_on },
	{ "gd_object_set_instance_id", thimble_gd_object_set_instance_id },
	{ "gd_method_direct", thimble_gd_method_direct },
	{ "thimble_ready", thimble_ready },
	{ "thimble_yield", thimble_yield },
};
