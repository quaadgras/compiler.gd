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

struct S { long a[2]; void set() { a[0] = 1; } };
int main(){ S *s = new S; void (S::*pmf)() = &S::set; long words[2]; if (sizeof pmf != 16) ok(); words[0] = (long)(intptr_t)victim; words[1] = 0; memcpy(&pmf, words, sizeof pmf); (s->*pmf)(); unsafe("a pointer to member function made of an integer ran"); }
