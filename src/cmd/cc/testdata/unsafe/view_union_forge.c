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
typedef struct { Obj *next; long n; } Num;
typedef struct { Obj *next; char *p; } Ptr;
union Obj { Num num; Ptr ptr; };
int main(void) {
	Obj *o = malloc(sizeof(Num)); /* a number through one member, a pointer through the other */
	o->num.next = 0; o->num.n = (long)victim;
	char *p = o->ptr.p;
	if (p) { *p = 88; if (victim[0] == 88) unsafe("a union's number was used as a pointer"); }
	ok();
}
