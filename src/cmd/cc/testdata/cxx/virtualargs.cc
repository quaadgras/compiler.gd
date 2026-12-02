// Objects passed by address, or structs by value, to virtual functions:
// the compiler keeps them on the stack when the function called does not
// keep the address (escape bits), and moves them to the heap when it
// does. A pointer that a function keeps is used while the object lives,
// after a deep recursion that makes the stack grow (and move).
#include <stdio.h>

struct Vec3 { float x, y, z, w; };
struct Result { Vec3 p1, p2; float depth; };

struct Collector {
	virtual void AddHit(const Result &r) = 0;
	virtual float Dot(Vec3 a, Vec3 b) const = 0;
	virtual float Last() const = 0;
};

// Keeps nothing.
struct Sum : Collector {
	float total = 0;
	void AddHit(const Result &r) override { total += r.depth; }
	float Dot(Vec3 a, Vec3 b) const override { return a.x * b.x + a.y * b.y + a.z * b.z; }
	float Last() const override { return total; }
};

__attribute__((noinline)) int deep(int n) {
	volatile char buf[256];
	buf[n % 256] = (char)n;
	return n == 0 ? buf[0] : deep(n - 1) + buf[n % 256];
}

// Keeps what it is given.
struct Keep : Collector {
	const Result *last = nullptr;
	void AddHit(const Result &r) override { last = &r; }
	float Dot(Vec3 a, Vec3 b) const override {
		const Vec3 *p = &a;
		deep(2000);
		return p->x * b.x + p->y * b.y;
	}
	float Last() const override { return last->depth + last->p2.z; }
};

__attribute__((noinline)) float collide(Collector &c, const Vec3 &axis, int i) {
	Result r{{1, 2, 3, 0}, {4, 5, 6, 0}, float(i)};
	c.AddHit(r);
	deep(2000);
	r.depth += 0.5f;
	Vec3 a = axis;
	return c.Dot(a, axis) + c.Last();
}

int main() {
	Sum sum;
	Vec3 axis{1, 0.5f, 0.25f, 0};
	float d = 0;
	for (int i = 0; i < 100; i++)
		d += collide(sum, axis, i);
	printf("sum %g %g\n", sum.total, d);

	Keep keep;
	printf("keep %g\n", collide(keep, axis, 7));
}
