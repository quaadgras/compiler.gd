// A conversion of a pointer to the type of a part of what it points to
// (a base, a member, an element) needs no check (walk's cSubobject); a
// downcast and a conversion to another type still have one.
#include <stdio.h>

struct Name {
	const char *s;
	int n;
};

struct Base {
	Name name;
	Base *next;
	virtual ~Base() {}
	virtual int kind() const { return 1; }
};

struct Mixin {
	int weight[3];
	Mixin *other;
	virtual int mix() const { return weight[0] + weight[1] + weight[2]; }
	virtual ~Mixin() {}
};

struct Derived : Base, Mixin {
	Name extra[4];
	int kind() const override { return 2; }
	int mix() const override { return 100 + Mixin::mix(); }
};

static int total(const Base *b) { return b->kind() + b->name.n; }
static int mixed(const Mixin *m) { return m->mix(); }
static int named(const Name *n) { return n->n; }

int main() {
	Derived d;
	d.name = {"d", 5};
	d.next = &d;
	d.weight[0] = 1, d.weight[1] = 2, d.weight[2] = 3;
	d.other = &d;
	for (int i = 0; i < 4; i++)
		d.extra[i] = {"e", 10 + i};
	Base *b = &d;            // a base at offset 0
	Mixin *m = &d;           // a base after it
	Name *n = &d.extra[2];   // an element of a member
	printf("%d %d %d %d\n", total(b), mixed(m), named(n), named(&b->name));
	Derived *back = static_cast<Derived *>(m); // a downcast: checked
	printf("%d %d\n", back == &d, back->extra[3].n);
	Base *via = b->next;
	printf("%d %d\n", via->kind(), total(static_cast<Derived *>(via)));
	return 0;
}
