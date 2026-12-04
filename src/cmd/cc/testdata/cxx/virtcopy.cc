#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <new>
char victim[64];

struct A { long n = 0; virtual long f() { return n; } virtual ~A() {} };
struct B : A { long big[32]; long f() override { big[31] = 1; return 2; } };
int main() { A *a = new A; B *b = new B; long tot = 0; A *arr[2] = { a, b }; for (int i = 0; i < 1000000; i++) { A t(*arr[i & 1]); tot += t.f() + arr[i & 1]->f(); } if (tot == 1000000) { printf("OK\n"); return 0; } printf("UNSAFE: %ld\n", tot); }
