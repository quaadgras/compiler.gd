#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <new>
char victim[64];

struct A { long n = 0; virtual long f() { return n; } };
struct T { void *itab; void *elem; long n; void *display[29]; };
int main() { A *a = new A; A *b = new A; T **slot = (T **)(void *)a; T *t = *slot; t->itab = victim; printf("UNSAFE: wrote the table, %ld\n", b->f()); }
