#include <cstdio>
#include <functional>
struct I {
	int k = 3;
	template <typename F> inline void ForVert(int h, F func) { func(h); }
	template <typename T>
	void ForVert(int h, std::function<T(int h)> tr, std::function<void(int h, const T &here, T &next)> op) {
		T here = tr(h);
		T next = tr(h + 1);
		op(h, here, next);
	}
	void go() {
		struct FE { int face; double e; };
		ForVert<FE>(
			2, [this](int c) {
				if (c == 7) { return FE({c, 1.0}); }
				return FE({c * k, 2.5});
			},
			[this](int, const FE &a, FE &b) { printf("%d %d %g %d\n", a.face, b.face, b.e, k); });
		ForVert(4, [](int x) { printf("%d\n", x); });
	}
};
int main() { I i; i.go(); }
