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
typedef union Obj Obj;
typedef struct { Obj *next; long a; } Small;
typedef struct { Obj *next; long a, b[8]; } Large;
union Obj { Small s; Large l; };
int main(void) {
	Obj *o = malloc(sizeof(Small)); long *after = malloc(sizeof(Small));
	after[0] = after[1] = 1; o->s.next = 0; vn = 7;
	for (int i = 0; i <= vn; i++) o->l.b[i] = 2; /* past what was allocated */
	unsafe("a union's member was written past its object");
}
