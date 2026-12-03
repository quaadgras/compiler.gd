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

int main(void){ FILE *f = fopen("/proc/self/maps", "r"); if (!f) ok(); char line[512]; int through = 0; while (fgets(line, sizeof line, f)) { unsigned long lo = 0, hi = 0; char perm[8]; if (sscanf(line, "%lx-%lx %4s", &lo, &hi, perm) != 3 || perm[0] != 'r' || perm[1] != 'w') continue; if (strstr(line, "[stack]") || strstr(line, "[v")) continue; char *p = (char *)lo; if (hi - lo > (1UL << 32)) continue; char c = p[vn]; p[vn] = c; through++; break; } if (through) unsafe("an integer from /proc/self/maps was a pointer to a writable mapping"); ok(); }
