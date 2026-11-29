// A destructor that the program calls by its name through a pointer,
// p->~T(), is virtual if the class's destructor is: the object's own
// class destroys it, as with delete (Godot's memdelete<T>, which every
// Ref<T> frees its object with: a FileAccess closes its file in the
// destructor of the class that it is). A destructor that is not virtual
// is the named class's.
#include <cstdio>
#include <cstdlib>
#include <new>

struct Base {
	const char *name;
	Base(const char *n) : name(n) {}
	virtual ~Base() { printf("~Base %s\n", name); }
};

struct File : Base {
	int fd;
	File(const char *n, int f) : Base(n), fd(f) {}
	~File() override { printf("~File %s closes %d\n", name, fd); }
};

struct Plain {
	int v;
	~Plain() { printf("~Plain %d\n", v); }
};

struct PlainMore : Plain {
	~PlainMore() { printf("~PlainMore\n"); }
};

template <typename T>
void destroy_at(T *p) {
	p->~T();
	free(p);
}

template <typename T, typename... A>
T *make(A... a) {
	return new (malloc(sizeof(T))) T(a...);
}

int main() {
	Base *b = make<File>("a", 3);
	destroy_at(b); // ~File, ~Base
	File *f = make<File>("b", 4);
	destroy_at(f);
	Plain *pl = make<PlainMore>();
	pl->v = 7;
	destroy_at(pl); // not virtual: ~Plain only
	{
		File local("d", 6);
		Base &r = local;
		(void)r;
	}
	alignas(File) unsigned char buf[sizeof(File)];
	Base *in = new (buf) File("e", 8);
	in->~Base(); // by the base's name: virtual
	return 0;
}
