// As aggmember.cc, with the pointer in a member of the member, from a
// U"..." literal: Godot's unicode_ranges, Strings by U"...".
#include <stdio.h>
template <typename T> struct Cow {
	T *_ptr = nullptr;
};
struct Str {
	Cow<char32_t> _cowdata;
	Str() {}
	Str(const char32_t *s) { _cowdata._ptr = (char32_t *)s; printf("ctor\n"); }
	Str(const char *s) { printf("ctor8\n"); }
	bool is_empty() const { return !_cowdata._ptr; }
};
struct Range { int start, end; Str name; };
static Range ranges[] = {
	{ 0, 127, U"Basic Latin" },
	{ 128, 255, U"Latin-1" },
	{ 0, 0, Str() },
};
int main() {
	for (int i = 0; !ranges[i].name.is_empty(); i++)
		printf("%d %d %c\n", ranges[i].start, ranges[i].end, (char)ranges[i].name._cowdata._ptr[0]);
}
