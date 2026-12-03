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

struct big { long a[100]; long tail; };
int main(void){ struct big *p = malloc(sizeof *p); p = realloc(p, 8); p->tail = 0x58; if (p->tail == 0x58 + vn) unsafe("realloc to less than its type: member stored past its end"); ok(); }
