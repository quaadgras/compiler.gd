// A pointer to before an array, which is stepped into it again.
#include <stdio.h>
#include <stdlib.h>

struct op { int code; const char *name; long v[3]; };

static long run(struct op *ops, int n) {
	long sum = 0;
	int again = 1;
	struct op *op;
	for (op = ops; op->code; op++) {
		sum += op->code * 10 + op->name[0];
		if (op->code == 3 && again) {
			again = 0;
			op = &ops[-1];
		}
	}
	return sum;
}

int main(void) {
	struct op *ops = calloc(8, sizeof *ops);
	for (int i = 0; i < 6; i++) {
		ops[i].code = i + 1;
		ops[i].name = i % 2 ? "odd" : "even";
	}
	printf("%ld\n", run(ops, 6));
	int *a = malloc(10 * sizeof *a), *p, n = 0;
	for (p = a + 9; p >= a; p--) *p = n++;
	for (p++; p < a + 10; p++) printf("%d ", *p);
	printf("\n");
	char *s = malloc(6), *q = s - 1;
	for (int i = 0; i < 5; i++) *++q = 'a' + i;
	*++q = 0;
	printf("%s\n", s);
	return 0;
}
