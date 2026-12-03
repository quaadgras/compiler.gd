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

struct A { virtual void f() {} long x; };
int main(){ A *a = new A; long v = (long)(intptr_t)victim; memcpy((void *)a, &v, sizeof v); a->f(); unsafe("a virtual call through an integer"); }
