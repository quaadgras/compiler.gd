// Values of bool that are known but for effects, for loops without a
// step, and a lambda first in a braced initializer.
#include <stdio.h>

struct Ops {
	void *user;
	int (*add)(int, int);
	int (*neg)(int);
};

int g(int x) {
	const bool wait = !(x > 100) || true;
	constexpr bool k = true;
	const bool q = x == x;
	bool z = (x > 3) && false;
	return wait + k + z + q;
}

int count(const char *s) {
	int i = 5, n = 0;
	for (; i-- != 0;) {
		if (s[i] == '.')
			continue;
		n++;
	}
	return n;
}

int main() {
	Ops ops = {nullptr, [](int a, int b) { return a + b; }, [](int a) { return -a; }};
	int table[] = {[0] = 4, [1] = 5};
	printf("%d %d %d %d %d\n", g(3), count("a.b.c"), ops.add(1, 2), ops.neg(4), table[1]);
}
