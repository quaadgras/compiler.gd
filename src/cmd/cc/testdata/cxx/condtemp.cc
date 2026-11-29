// A reference bound to a conditional whose condition makes a temporary on
// one side of && (Godot's Label: settings.is_valid() && settings->get_font()
// .is_valid() ? ... : ...): the temporary is made only if the left side is
// true, and is the full expression's; only what the reference binds to
// lives as long as it does.
#include <stdio.h>
struct R {
	int *p;
	R(int *q) : p(q) {}
	R(const R &o) : p(o.p) {}
	~R() {}
	bool ok() const { return p != nullptr; }
};
struct S {
	int x = 7;
	R f() const { return R((int *)&x); }
};
struct H {
	S *s;
	S *operator->() const { return s; }
	bool valid() const { return s != nullptr; }
};
static int calls;
static R def((int *)&calls);
int pick(const H &h) {
	const R &r = (h.valid() && h->f().ok()) ? h->f() : def;
	return *r.p;
}
int main() {
	S s;
	H good{&s}, none{nullptr};
	printf("%d %d\n", pick(good), pick(none));
	bool b = none.valid() && none->f().ok();
	bool c = !none.valid() || none->f().ok();
	printf("%d %d\n", b, c);
	return 0;
}
