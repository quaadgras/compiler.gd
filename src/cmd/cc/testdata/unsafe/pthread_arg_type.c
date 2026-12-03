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

#include <pthread.h>
struct big { long pad[100]; };
static void *body(struct big *b){ b->pad[vn + 99] = 0x5858585858585858; return 0; }
int main(void){ long *arg = malloc(8); pthread_t t; pthread_create(&t, 0, (void *(*)(void *))body, arg); pthread_join(t, 0); unsafe("a thread's body ran on a smaller object than its parameter's type"); }
