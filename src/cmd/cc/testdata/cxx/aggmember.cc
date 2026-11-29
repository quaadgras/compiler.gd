// A member of a class with constructors in an aggregate's initializer
// is copy-initialized by a converting constructor, not by brace elision
// into its members.
#include <stdio.h>
struct Str {
	const char *p;
	Str() : p(nullptr) {}
	Str(const char *s) : p(s) { printf("ctor %s\n", s); }
	bool is_empty() const { return !p || !*p; }
};
struct Range { int start, end; Str name; };
static Range ranges[] = {
	{ 0, 127, "Basic Latin" },
	{ 128, 255, "Latin-1" },
	{ 0, 0, Str() },
};
int main() {
	Range local[] = { { 1, 2, "local" }, { 0, 0, Str() } };
	for (int i = 0; !ranges[i].name.is_empty(); i++)
		printf("%d %d %s\n", ranges[i].start, ranges[i].end, ranges[i].name.p);
	printf("%s\n", local[0].name.p);
}
