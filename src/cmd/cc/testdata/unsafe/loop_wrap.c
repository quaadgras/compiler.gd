#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <pthread.h>
static volatile int vn; /* defeats constant folding */
static void *volatile vg;
static void *launder(void *p) { vg = p; return vg; }
static void unsafe(const char *what) { printf("UNSAFE: %s\n", what); exit(0); }
static void ok(void) { printf("OK\n"); exit(0); }
/* The index wraps to one below the array. */
static long sum(char *a, unsigned char from, int n) { long s = 0; for (int k = 0; k < n; k++) s += a[(signed char)(from + k)]; return s; }
int main(void) { char *a = calloc(128, 1); vn = 100; vn = sum(a, vn, 60); unsafe("an index that wrapped was used"); }
