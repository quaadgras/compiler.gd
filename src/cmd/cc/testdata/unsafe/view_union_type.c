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
typedef struct { Obj *next; char **pp; } A;
typedef struct { Obj *next; long *lp; } B;
union Obj { A a; B b; };
int main(void) {
	char *s = victim; char **cell = malloc(sizeof *cell); *cell = s;
	Obj *o = malloc(sizeof(A)); o->a.next = 0; o->a.pp = cell;
	long *lp = o->b.lp; *lp += 1; /* a pointer to a pointer, as one to a number */
	if (*cell == victim + 1 && **cell == 'a') unsafe("a pointer was changed through a union's other member");
	ok();
}
