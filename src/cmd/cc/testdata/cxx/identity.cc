#include <cstdio>
#include <type_traits>
#include <utility>
template <class T, int M> struct vec;
template <class T, int M, int N> struct mat;
template <class T, class U> struct converter {};
namespace detail {
template <class T, class U>
using conv_t = typename std::enable_if<!std::is_same<T, U>::value, decltype(converter<T, U>{}(std::declval<U>()))>::type;
}
template <class T> struct vec<T, 2> { T x, y; constexpr vec() : x(), y() {} constexpr vec(const T &x_, const T &y_) : x(x_), y(y_) {} 
  template <class U, class = detail::conv_t<vec, U>> constexpr vec(const U& u) : vec(converter<vec, U>{}(u)) {}
};
template <class T, int M>
struct mat<T, M, 2> {
	using V = vec<T, M>;
	V x, y;
	constexpr mat() : x(), y() {}
	constexpr mat(const V &x_, const V &y_) : x(x_), y(y_) {}
	constexpr explicit mat(const T &s) : x(s, s), y(s, s) {}
	template <class U, class = detail::conv_t<mat, U>>
	constexpr mat(const U &u) : mat(converter<mat, U>{}(u)) {}
	template <class U, class = detail::conv_t<U, mat>>
	constexpr operator U() const { return converter<U, mat>{}(*this); }
};
struct identity_t { constexpr explicit identity_t(int) {} };
template <class T> struct converter<mat<T, 2, 2>, identity_t> {
	constexpr mat<T, 2, 2> operator()(identity_t) const { return {{1, 0}, {0, 1}}; }
};
constexpr identity_t identity{1};
typedef mat<double, 2, 2> mat2;
struct Leaf { mat2 m; Leaf(const mat2 &m) : m(m) {} };
int main() {
	mat2 m = identity;
	mat2 n(identity);
	Leaf l(identity);
	printf("%g %g %g %g\n", m.x.x, n.y.y, l.m.x.y, l.m.y.y);
}
