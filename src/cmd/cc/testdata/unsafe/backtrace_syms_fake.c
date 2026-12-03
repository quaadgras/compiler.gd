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

#include <execinfo.h>
int main(void){ void *fake[4]; for (int i = 0; i < 4; i++) fake[i] = victim; char **s = backtrace_symbols(fake, 4000 + vn); unsafe("backtrace_symbols read past its array"); }
