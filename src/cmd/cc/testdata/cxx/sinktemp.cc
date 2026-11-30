// Temporary objects that only some paths of a function make: they are
// declared where they are used (sinkLocals), in a branch, a case, a
// loop, with what each prints in the order that C++ has it.
#include <stdio.h>

struct Str {
	const char *p;
	Str(const char *s) : p(s) { printf("+%s ", p); }
	Str(const Str &o) : p(o.p) { printf("=%s ", p); }
	~Str() { printf("-%s ", p); }
};

const Str *last;
int show(const Str &s) {
	last = &s;
	printf("[%s] ", s.p);
	return 1;
}
Str pick(const Str &a, bool same) { return same ? a : Str("other"); }

int branches(int x) {
	if (x < 0) {
		show("negative");
		return -1;
	}
	switch (x) {
	case 0:
		show("zero");
		break;
	case 1:
		if (show("one"))
			show("more");
		// fall through
	case 2:
		show(pick("two", x == 2));
		return 2;
	default:
		for (int i = 0; i < x; i++) {
			if (i == 2)
				continue;
			if (i > 3) {
				show("out");
				return 9;
			}
			show("in");
		}
	}
	return x > 4 ? show(x > 5 ? Str("big") : Str("bigger")) : show("end");
}

int gotos(int n) {
	int k = 0;
again:
	if (k > 5) {
		show("done");
		return k;
	}
	if (n & 1) {
		show("odd");
		n >>= 1;
		k++;
		goto again;
	}
	k += show("even") + 2;
	goto again;
}

int main() {
	for (int x = -1; x < 7; x++)
		printf("= %d\n", branches(x));
	for (int n = 0; n < 4; n++)
		printf("= %d\n", gotos(n));
	auto f = [](int x) {
		if (x)
			return show("lambda");
		return 0;
	};
	printf("= %d %d\n", f(0), f(1));
	return 0;
}
