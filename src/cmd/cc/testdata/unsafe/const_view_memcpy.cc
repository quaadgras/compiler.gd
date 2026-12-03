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

struct H { char *p; };
int main(){ H *h = new H; h->p = victim + 8; const long *cp = (const long *)h; long *wp; memcpy(&wp, &cp, sizeof wp); *wp = (long)(intptr_t)victim; *h->p = 88; if (victim[0] == 88) unsafe("a const view whose pointer was copied to one that is not const"); ok(); }
