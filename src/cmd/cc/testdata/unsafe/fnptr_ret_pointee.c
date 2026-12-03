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
static struct small *mk(void){ return malloc(sizeof(struct small)); }
int main(void){ struct big *(*fp)(void) = (struct big *(*)(void))mk; struct big *b = fp(); b->pad[vn + 99] = 0x58; unsafe("a function's result as a pointer to a larger type"); }
