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
int main(){ D *p = new D[2]; char *spray[64]; for (int i = 0; i < 64; i++) { spray[i] = (char *)malloc(16); memset(spray[i], 's', 16); } ((size_t *)p)[-1] = 1000 + vn; delete[] p; for (int i = 0; i < 64; i++) if (spray[i][0] != 's') unsafe("delete[] with a forged count reached another object"); if (count > 2) unsafe("delete[] destroyed more than the array has"); ok(); }
