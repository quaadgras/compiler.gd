// What an enumeration promotes to: the first of int, unsigned int, long
// and unsigned long that has all its values, if no type is fixed, and
// else the type that is.
#include <stdio.h>

enum Level { CORE, SERVERS, SCENE };
enum Fixed : unsigned { FA, FB };
enum Small : unsigned char { SA, SB };
enum Neg { NA = -1, NB };
enum Top { TA = 0x7fffffff };
enum Wide { WA = 0x80000000u };
enum NegWide { XA = -1, XB = 0x80000000u };
enum Long { LA = 0x100000000 };
enum Huge { HA = 0x8000000000000000u, HB };
enum Empty {};
enum { ANON = 3 };

template <typename T> const char *kind(T) { return "other"; }
template <> const char *kind(int) { return "int"; }
template <> const char *kind(unsigned) { return "unsigned"; }
template <> const char *kind(long) { return "long"; }
template <> const char *kind(unsigned long) { return "unsigned long"; }

const char *over(int) { return "int"; }
const char *over(unsigned) { return "unsigned"; }
const char *over(long) { return "long"; }

struct Bits {
	Level level : 4;
	Fixed fixed : 4;
};

template <typename E> const char *under() { return kind((__underlying_type(E))0); }

int main() {
	volatile int minus = -1;
	Level l = CORE;
	Fixed f = FA;
	Bits b = {SCENE, FB};
	printf("%d %d %d %d\n", l <= minus, f <= minus, l - 1 < 0, f - 1 < 0);
	printf("%d %d %d\n", CORE - 1 < 0, l > -1, -SCENE < 0);
	printf("%s %s %s %s\n", kind(+l), kind(+f), kind(+SA), kind(+NA));
	printf("%s %s %s %s %s\n", kind(+TA), kind(+WA), kind(+XA), kind(+LA), kind(+HA));
	printf("%s %s %s\n", kind(+Empty()), kind(+ANON), kind(ANON + 0));
	printf("%s %s %s\n", kind(l + 1), kind(l + 1u), kind(l | SERVERS));
	printf("%s %s %s\n", kind(~l), kind(-l), kind(l << 1));
	printf("%s %s\n", kind(true ? l : 0), kind(l));
	printf("%s %s %s\n", over(l), over(WA), over(LA));
	printf("%s %s %s %s\n", under<Level>(), under<Neg>(), under<Long>(), under<Huge>());
	printf("%s %d %d\n", kind(+b.level), b.level - 3 < 0, b.level - minus);
	printf("%d %d\n", (l * -5) / 2, (SCENE * minus) >> 1);
	printf("%f %f\n", (double)(l - 1), l - 1 + 0.5);
	switch (l - 1) {
	case -1:
		printf("minus one\n");
		break;
	default:
		printf("something else\n");
	}
	switch (l) {
	case CORE:
		printf("core\n");
		break;
	default:
		printf("not core\n");
	}
	int levels[3] = {1, 2, 3};
	int *end = levels + 3;
	Level two = SCENE;
	printf("%d %d\n", *(end - two), end[-two]);
	long long big = -two;
	printf("%lld %lld\n", big, (long long)(l - 1));
	static_assert(CORE - 1 < 0, "signed");
	constexpr long diff = CORE - SCENE;
	printf("%ld\n", diff);
	return 0;
}
