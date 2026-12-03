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

static void g(char **pp){ **pp = 88; }
int main(void){ long *s = malloc(8); *s = (long)(intptr_t)victim; void (*fp)(long *) = (void (*)(long *))g; fp(s); if (victim[0] == 88) unsafe("a call through a cast function pointer read a long as a pointer"); ok(); }
