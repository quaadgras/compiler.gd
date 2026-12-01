#pragma once
#include <stdio.h>

struct Hidden; // defined in b.cc only
struct Never;  // defined nowhere

template <class T>
struct Box {
	T items[4];
	int n = 0;
	void push(const T &v) { items[n++] = v; }
	T sum() const {
		T s = T();
		for (int i = 0; i < n; i++) {
			s = s + items[i];
		}
		return s;
	}
};

inline int counter() {
	static int calls = 100;
	return ++calls;
}

struct Registry {
	int made = 0;
	Registry() { printf("Registry made\n"); }
	static Registry &get() {
		static Registry r;
		return r;
	}
};

inline int shared_value = 7;

class Shape {
public:
	virtual ~Shape() {}
	virtual double area() const = 0;
	virtual const char *name() const;
	int describe() const {
		printf("%s %g\n", name(), area());
		return ++Registry::get().made;
	}
};

class Square : public Shape {
	double s;

public:
	Square(double s) : s(s) {}
	double area() const override { return s * s; }
	const char *name() const override { return "square"; }
};

struct Holder {
	Hidden *h = nullptr;
	Never *n = nullptr;
	Shape *s = nullptr;
};

Shape *make_circle(double r);
Hidden *make_hidden(int v);
int hidden_value(const Hidden *h);
int use_holder(Holder &h);
typedef int (*binop)(int, int);
binop get_op(int which);
inline int add_op(int a, int b) { return a + b; }
extern int global_count;
extern const char *global_name;

// Thread-locals that b.cc defines, a template's member among them.
extern thread_local int tls_count;
template <int N>
struct Tagged {
	struct Data {
		int v;
		Data(int v) : v(v) {}
	};
	static thread_local Data data;
	int get() const { return ++data.v; }
};

// Comb's members are defined in b.cc, which instantiates it and fill
// explicitly: template class C<T>; template void f(...).
template <class T>
class Comb {
	T s[2];
	int n;

public:
	explicit Comb(int n);
	~Comb();
	void reset(int k);
	T &sel(int i);
	int dist() const;
	static int live();
};
template <class T>
struct Find {
	Comb<T> c;
	Find(int n) : c(n) {}
	int one(int k) {
		c.reset(k);
		c.sel(1) += 4;
		return c.dist() + Comb<T>::live();
	}
};
template <int N>
void fill(int (&a)[N], const int *from);
