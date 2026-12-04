#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <stddef.h>
static void *volatile vg;
static void *launder(void *p) { vg = p; return vg; }
static void unsafe(const char *what) { printf("UNSAFE: %s\n", what); exit(0); }
static void ok(void) { printf("OK\n"); exit(0); }
char victim[16] = "safe";

struct A { long n; };
struct B { char *p; };
static void take(struct B *b) { *b->p = 88; }
static void fine(struct A *a) { a->n++; }
int main(void){
	/* A call through a pointer whose parameter points to a struct calls the
	   function itself only if it is of that type: one of another type is
	   given the pointer converted, and checked. */
	void (*f)(struct A *) = fine;
	struct A a = { (long)(intptr_t)victim };
	f(&a);
	a.n--;
	f = (void (*)(struct A *))launder((void *)take);
	f(&a);
	if (victim[0] == 88) unsafe("a function was called with a struct of integers for its struct of pointers");
	ok();
}
