// A pointer to a function kept as an integer in an array of ints, at an
// int's alignment, and made a pointer again (Godot's GDScript caches its
// operators' evaluators in its code): it is the function.
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
typedef int (*op_fn)(int, int);
static int add(int a, int b) { return a + b; }
static int mul(int a, int b) { return a * b; }
static void put(int *at, op_fn f) { uint64_t v = (uint64_t)(uintptr_t)f; memcpy(at, &v, sizeof v); }
static op_fn get(const int *at) { uint64_t v; memcpy(&v, at, sizeof v); return (op_fn)(uintptr_t)v; }
int main(void) {
	int *code = malloc(16 * sizeof(int));
	memset(code, 0, 16 * sizeof(int));
	put(&code[7], add);
	printf("%d\n", get(&code[7])(3, 4));
	put(&code[3], mul);
	op_fn g = get(&code[3]);
	printf("%d %d\n", g(3, 4), g == mul);
	return 0;
}
