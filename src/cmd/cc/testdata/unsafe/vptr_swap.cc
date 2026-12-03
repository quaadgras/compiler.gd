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

struct A { virtual void f() {} long x; };
struct B { virtual void g() { pad[vn + 99] = 0x5858585858585858; } long pad[100]; };
int main(){ A *a = new A; B *b = new B; char *spray[64]; for (int i = 0; i < 64; i++) { spray[i] = (char *)malloc(16); memset(spray[i], 's', 16); } memcpy((void *)a, (void *)b, sizeof(void *)); a->f(); long *l = (long *)launder(a); for (int i = 0; i < 64; i++) if (spray[i][0] != 's') unsafe("a virtual call of another class's function wrote another object"); unsafe("a virtual call ran another class's function on a smaller object"); }
