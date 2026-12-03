#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <stddef.h>
static volatile int vn; /* defeats constant folding */
static void *volatile vg;
static void *launder(void *p) { vg = p; return vg; }
static void unsafe(const char *what) { printf("UNSAFE: %s\n", what); exit(0); }
static void ok(void) { printf("OK\n"); exit(0); }
char victim[16] = "safe";

struct small { long x; };
struct big { long pad[100]; };
union fu { void (*a)(struct small *); void (*b)(struct big *); };
static void g(struct big *b){ b->pad[vn + 99] = 0x5858585858585858; }
int main(void){ union fu u; u.b = g; struct small *s = malloc(sizeof *s); u.a(s); unsafe("a function pointer read through a union as another type ran"); }
