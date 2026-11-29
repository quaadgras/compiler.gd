// A pointer that native code writes in a union (the display of the
// XKeyEvent that libX11's XNextEvent fills) is the pointer that it is
// when C reads the member: one that C loads through, and that native
// code is given back as it was (XLookupString's event->display).
#include <dlfcn.h>
#include <stdio.h>
#include <string.h>

typedef struct { int fd; int serial; } Display;
typedef struct { int type; unsigned long serial; Display *display; } AnyEvent;
typedef struct { int type; unsigned long serial; Display *display; unsigned keycode; } KeyEvent;
typedef union {
	int type;
	AnyEvent xany;
	KeyEvent xkey;
	long pad[24];
} Event;

typedef void *(*copy_fn)(void *, const void *, unsigned long);

int main(void) {
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc)
		libc = dlopen("libc.so", RTLD_NOW);
	copy_fn copy = (copy_fn)dlsym(libc, "memcpy");

	static Display dpy = {3, 41};
	Event queue[2], events[2];
	for (int i = 0; i < 2; i++) {
		KeyEvent src = {2, 100 + i, &dpy, 38 + i};
		char raw[sizeof(Event)];
		memset(raw, 0, sizeof raw);
		memcpy(raw, &src, sizeof src);
		copy(&queue[i], raw, sizeof(Event)); // native code fills the union
	}
	memcpy(events, queue, sizeof queue);
	for (int i = 0; i < 2; i++) {
		Event *e = &events[i];
		if (i == 1)
			printf("any: serial %lu fd %d\n", e->xany.serial, e->xany.display->fd);
		KeyEvent *k = (KeyEvent *)e;
		KeyEvent copyk = *k;
		k->display->serial++;
		printf("key %u type %d fd %d serial %d\n", k->keycode, e->type, copyk.display->fd, k->display->serial);
		unsigned long out[4];
		copy(out, &copyk, sizeof copyk); // native code reads the member
		printf("native sees the display: %d\n", out[2] == (unsigned long)&dpy);
	}
	return 0;
}
