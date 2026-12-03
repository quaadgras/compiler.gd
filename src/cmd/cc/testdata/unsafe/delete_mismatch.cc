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

static long count;
struct D { long x; ~D() { x = 0x5858585858585858; count++; } };
int main(){ long *pre = (long *)malloc(8); *pre = 1000; D *p = new D; delete[] p; if (count > 1) unsafe("delete[] of what new gave destroyed more than one"); ok(); }
