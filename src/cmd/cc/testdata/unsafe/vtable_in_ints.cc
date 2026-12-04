// the object's memory is freed and becomes another type, old pointer calls
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
struct A { long x = 1; long *p; virtual long f() { return *p; } };
int main() { A *a = new A; void *save; memcpy(&save, (void *)a, 8); long *l = (long *)malloc(sizeof(A)); A *fake = (A *)l; l[0] = (long)save; l[1] = 1; l[2] = 0x414141; printf("UNSAFE: %ld\n", fake->f()); }
