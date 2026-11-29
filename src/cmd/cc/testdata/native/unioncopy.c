// A union that native code filled, read as one member and then another
// (an XEvent's xany, then its xconfigure), and copied into an array that
// realloc grows (Godot's LocalVector<XEvent>): every member is what the
// bytes are.
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
typedef struct { int type; unsigned long serial; int send_event; void *display; unsigned long window; } AnyEvent;
typedef struct { int type; unsigned long serial; int send_event; void *display; unsigned long event, window; int x, y, width, height; } ConfigureEvent;
typedef union { int type; AnyEvent xany; ConfigureEvent xconfigure; long pad[24]; } Event;
typedef void *(*fill_fn)(Event *, const void *, unsigned long);
static unsigned long changed(Event *e) { return e->xany.window + (unsigned long)e->xconfigure.width; }
int main(void) {
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc) libc = dlopen("libc.so", RTLD_NOW);
	fill_fn fill = (fill_fn)dlsym(libc, "memcpy");
	ConfigureEvent src = {22, 1, 0, (void *)0x1000, 7, 9, 1, 2, 640, 480};
	Event local;
	fill(&local, &src, sizeof src);
	printf("local %lu\n", changed(&local));
	// Copies in a growing array, as Godot's LocalVector<XEvent>.
	Event *v = NULL;
	int n = 0;
	for (int i = 0; i < 5; i++) {
		Event e;
		src.width = 100 + i;
		fill(&e, &src, sizeof src);
		v = realloc(v, (n + 1) * sizeof *v);
		v[n++] = e;
	}
	unsigned long sum = 0;
	for (int i = 0; i < n; i++)
		if (v[i].type == 22) sum += changed(&v[i]);
	printf("array %lu\n", sum);
	return 0;
}
