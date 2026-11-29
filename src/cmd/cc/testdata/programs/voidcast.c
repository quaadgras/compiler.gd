// A cast to void of a call that returns void, through a member that is a
// function pointer (FreeType's cffgload.c: (void)(...)->get_metrics(...)).
#include <stdio.h>
typedef void (*fn)(int, int *);
typedef struct { fn get; } S;
static void f(int a, int *r) { *r = a * 2; }
int main(void) {
	S s = {f};
	S *p = &s;
	int r = 0;
	(void)(p->get)(3, &r);
	(void)((S *)p)->get(4, &r);
	(void)( ((S *)p)->get( 5, &r ) );
	printf("%d\n", r);
	return 0;
}
