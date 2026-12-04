// derived table planted on a base object: slot beyond base's table
#include <stdio.h>
#include <string.h>
struct A { long x = 1; virtual long f() { return x; } };
struct B : A { long y[4] = {2,3,4,5}; virtual long g() { return y[3]; } };
int main() { A *a = new A; B *b = new B; memcpy((void *)a, (void *)b, sizeof(void *)); printf("UNSAFE: %ld\n", ((B *)a)->g()); }
