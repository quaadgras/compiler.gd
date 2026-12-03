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

struct ints { long a; };
struct ptrs { char *p; };
static void g(struct ptrs *b){ *b->p = 88; }
int main(void){ struct ints *s = malloc(sizeof *s); s->a = (long)(intptr_t)victim; void (*fp)(struct ints *) = (void (*)(struct ints *))g; fp(s); if (victim[0] == 88) unsafe("a call through a cast function pointer read an integer as a pointer"); ok(); }
