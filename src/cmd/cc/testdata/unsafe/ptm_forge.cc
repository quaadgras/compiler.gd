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

struct S { long a; long b; };
int main(){ S *s = new S; char *spray[64]; for (int i = 0; i < 64; i++) { spray[i] = (char *)malloc(16); memset(spray[i], 's', 16); } long S::*pm = &S::b; long off = 8 * (1000 + vn); memcpy(&pm, &off, sizeof off); s->*pm = 0x5858585858585858; if (s->*pm == 0x5858585858585858) unsafe("a forged pointer to member stored outside the object"); ok(); }
