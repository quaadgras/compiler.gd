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

int main(void){ char **pp = malloc(8); *pp = victim + 8; unsigned long sh = 0x400000000000UL + ((unsigned long)(uintptr_t)pp >> 3); unsigned char *s = (unsigned char *)sh; unsigned char c = s[vn]; s[vn] = c; unsafe("an integer was a pointer into the shadow of C's memory"); }
