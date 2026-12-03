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

struct big { long a[100]; };
int main(void){ struct big *p = malloc(8); char *spray[64]; for (int i = 0; i < 64; i++) { spray[i] = malloc(8); memset(spray[i], 's', 8); } for (int i = 1; i < 100; i++) p->a[vn + i] = 0x5858585858585858; for (int i = 0; i < 64; i++) if (spray[i][0] != 's') unsafe("malloc of less than its type reached another object"); if (p->a[vn + 50] == 0x5858585858585858) unsafe("malloc of less than its type stored past its end"); ok(); }
