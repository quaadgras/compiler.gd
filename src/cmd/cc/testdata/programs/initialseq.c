// A member read through a pointer to a bigger struct that shares a
// common initial sequence with the object's (FreeType's
// AF_LATIN_CONSTANT, which reads units_per_em of CJK metrics as Latin
// metrics).
#include <stdio.h>
#include <stdlib.h>
typedef struct Root { int script; void *globals; } Root;
typedef struct Small { Root root; unsigned upem; long axis[2]; } Small;
typedef struct Big { Root root; unsigned upem; long axis[64]; } Big;
#define CONSTANT(m, c) (((c) * (long)((Big *)(m))->upem) / 2048)
static long width(Small *m) { return CONSTANT(m, 50); }
int main(void) {
	Small *h = calloc(1, sizeof *h);
	h->upem = 2048;
	h->root.script = 7;
	Small s = {{3, 0}, 1000, {1, 2}};
	((Big *)h)->upem += 2048;
	printf("%ld %ld %d %d\n", width(h), width(&s), ((Big *)&s)->root.script, ((Big *)h)->root.script);
	return 0;
}
