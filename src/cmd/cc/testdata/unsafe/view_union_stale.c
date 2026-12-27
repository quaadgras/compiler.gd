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
static void bump(long *n) { *n += 1; }
int main(void) {
	Obj *o = malloc(sizeof(Ptr));
	o->num.next = 0; long *n = &o->num.n; *n = 5;
	o->ptr.p = victim; bump(n); /* the number's address, from before */
	if (o->ptr.p == victim + 1 && *o->ptr.p == 'a') unsafe("a union's pointer was changed as a number");
	ok();
}
