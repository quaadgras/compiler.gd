#include <cstdio>
#include <utility>
#include <type_traits>
#define AR(E) -> decltype ((E)) { return (E); }
template <typename T> static inline const T &At(const void *p, unsigned o) { return *reinterpret_cast<const T *>((const char *)p + o); }
template <typename T> static inline T &At(void *p, unsigned o) { return *reinterpret_cast<T *>((char *)p + o); }
template <typename Type, typename TObject, typename ...Ts>
static inline auto After(const TObject &X, Ts... args) AR((At<Type>(&X, X.get_size(std::forward<Ts> (args)...))))
template <typename Type, typename TObject, typename ...Ts>
static inline auto After(TObject &X, Ts... args) AR((
  sizeof(int[std::is_const<TObject>::value ? -1 : +1]) > 0 ? At<Type>(&X, X.get_size(std::forward<Ts> (args)...)) : *reinterpret_cast<Type*> (0)
))
struct O { int v; unsigned get_size() const { return 4; } static int st(int x) { return x + 1; } };
struct Num { unsigned char b[4]; };
int main() {
	O o[3] = {{1}, {2}, {3}};
	Num &n = After<Num>(o[0]);
	n.b[0] = 9;
	const O &c = o[1];
	const Num &m = After<Num>(c);
	printf("%d %d\n", o[1].v, m.b[0]);
	int (*f)(int) = o[0].st;
	printf("%d\n", f(1));
}
