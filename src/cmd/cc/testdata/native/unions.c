// A union whose members have pointers, written and read by native code
// (as libX11's XNextEvent fills an XEvent and XSendEvent sends one): C's
// members see what native code wrote, and native code what C wrote
// (internal/c23's unionArg).
#include <dlfcn.h>
#include <stdio.h>
#include <string.h>

typedef struct { int type; unsigned long serial; void *display; int x, y; unsigned state, button; } ButtonEvent;
typedef struct { int type; unsigned long serial; void *display; unsigned keycode; } KeyEvent;
typedef union {
	int type;
	ButtonEvent xbutton;
	KeyEvent xkey;
	long pad[24];
} Event;

typedef void *(*fill_fn)(Event *, const void *, unsigned long);
typedef void *(*read_fn)(void *, const Event *, unsigned long);

int main(void) {
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc)
		libc = dlopen("libc.so", RTLD_NOW);
	fill_fn fill = (fill_fn)dlsym(libc, "memcpy");
	read_fn rd = (read_fn)dlsym(libc, "memcpy");

	// Native code writes the union: C reads a member.
	Event e;
	e.xkey.type = 2, e.xkey.keycode = 38; // a value of another member first
	ButtonEvent src = {4, 77, (void *)0x1000, 10, 20, 0x10, 3};
	fill(&e, &src, sizeof src);
	printf("type %d button %u at %d,%d state %x serial %lu\n", e.type, e.xbutton.button, e.xbutton.x, e.xbutton.y, e.xbutton.state, e.xbutton.serial);
	KeyEvent k = {2, 5, 0, 66};
	fill(&e, &k, sizeof k);
	printf("type %d keycode %u\n", e.type, e.xkey.keycode);

	// C writes a member: native code reads the union.
	Event out;
	memset(&out, 0, sizeof out);
	out.xbutton.type = 5, out.xbutton.button = 2, out.xbutton.x = 7;
	ButtonEvent got;
	rd(&got, &out, sizeof got);
	printf("native read: type %d button %u x %d\n", got.type, got.button, got.x);
	return 0;
}
