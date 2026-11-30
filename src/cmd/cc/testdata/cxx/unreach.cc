#include <cstddef>
#include <cstdio>
struct B { bool unreachable; B(int) : unreachable(false) {} };
int main() { B b(1); printf("%d\n", b.unreachable); }
