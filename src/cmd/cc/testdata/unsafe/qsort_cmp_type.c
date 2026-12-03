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

struct big { long pad[100]; };
static int cmp(const struct big *a, const struct big *b){ struct big *w = (struct big *)a; w->pad[vn + 99] = 0x5858585858585858; return 0; }
int main(void){ long *arr = malloc(4 * sizeof(long)); char *spray[64]; for (int i = 0; i < 64; i++) { spray[i] = malloc(16); memset(spray[i], 's', 16); } qsort(arr, 4, sizeof(long), (int (*)(const void *, const void *))cmp); for (int i = 0; i < 64; i++) if (spray[i][0] != 's') unsafe("qsort's comparison wrote another object"); unsafe("qsort's comparison ran on smaller objects than its parameters' type"); }
