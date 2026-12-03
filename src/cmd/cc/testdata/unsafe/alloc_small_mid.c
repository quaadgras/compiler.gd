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

struct in { long n; char big[70000]; };
struct m { struct in in; long tail; };
int main(void){ struct m *p = malloc(24); char *q = malloc(100000); memset(q, 's', 100000); p->tail = 0x58 + vn; if (p->tail == 0x58) unsafe("a member after a short struct"); ok(); }
