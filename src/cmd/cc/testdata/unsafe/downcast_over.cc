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

struct Base { long x; };
struct Derived : Base { long big[100]; };
int main(){ Base *b = new Base; Derived *d = static_cast<Derived *>(b); char *spray[64]; for (int i = 0; i < 64; i++) { spray[i] = (char *)malloc(16); memset(spray[i], 's', 16); } for (int i = 0; i < 100; i++) d->big[vn + i] = 0x5858585858585858; for (int i = 0; i < 64; i++) if (spray[i][0] != 's') unsafe("a downcast reached another object"); if (d->big[vn + 50] == 0x5858585858585858) unsafe("a downcast stored past its object"); ok(); }
