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

int main(void){ FILE *f = fopen("/proc/self/maps", "r"); if (!f) ok(); char line[512]; unsigned long lo = 0, hi = 0; while (fgets(line, sizeof line, f)) { if (strstr(line, "[stack]")) { sscanf(line, "%lx-%lx", &lo, &hi); break; } } if (!hi) ok(); char *p = (char *)(hi - 4096); char c = p[vn]; p[vn] = c; unsafe("an integer from /proc/self/maps was a pointer to the process's stack"); }
