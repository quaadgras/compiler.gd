// A pointer one before the first element of an array in a struct, made
// to be compared and not used (FreeType's autofit: before = edge - 1).
#include <stdio.h>
#include <stdlib.h>
typedef struct Seg { long pos; struct Seg *link; int flags; } Seg;
typedef struct Edge { int flags; long pos; struct Edge *serif; } Edge;
typedef struct Axis { int n; Seg segs[3]; Edge edges[4]; } Axis;
int main(void) {
	Axis *ax = calloc(1, sizeof *ax);
	for (int i = 0; i < 4; i++) ax->edges[i].flags = i == 1;
	int found = 0;
	for (Edge *e = ax->edges; e < ax->edges + 4; e++) {
		Edge *before;
		for (before = e - 1; before >= ax->edges; before--)
			if (before->flags & 1) { found++; break; }
	}
	printf("%d\n", found);
	Axis local = {0};
	local.edges[0].flags = 1;
	Edge *e = local.edges, *b;
	for (b = e - 1; b >= local.edges; b--) found += 100;
	printf("%d\n", found);
	return 0;
}
