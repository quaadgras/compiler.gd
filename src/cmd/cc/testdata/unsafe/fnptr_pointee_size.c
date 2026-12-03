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
static void g(struct big *b){ for (int i = 1; i < 100; i++) b->pad[vn + i] = 0x5858585858585858; }
int main(void){ struct small *s = malloc(sizeof *s); char *spray[64]; for (int i = 0; i < 64; i++) { spray[i] = malloc(16); memset(spray[i], 's', 16); } void (*fp)(struct small *) = (void (*)(struct small *))g; fp(s); for (int i = 0; i < 64; i++) if (spray[i][0] != 's') unsafe("a call through a cast function pointer wrote another object"); unsafe("a function ran on a smaller object than its parameter's type"); }
