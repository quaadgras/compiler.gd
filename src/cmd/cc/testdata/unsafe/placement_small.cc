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

#include <new>
struct Big { long a[100]; Big() { for (int i = 0; i < 100; i++) a[i] = 0x5858585858585858; } };
int main(){ char *buf = (char *)malloc(8); char *spray[64]; for (int i = 0; i < 64; i++) { spray[i] = (char *)malloc(16); memset(spray[i], 's', 16); } Big *b = new (buf) Big; for (int i = 0; i < 64; i++) if (spray[i][0] != 's') unsafe("placement new reached another object"); if (b->a[vn + 50] == 0x5858585858585858) unsafe("placement new stored past its buffer"); ok(); }
