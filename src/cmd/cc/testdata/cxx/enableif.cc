#include <cstdio>
#include <cstdint>
#include <type_traits>
template <bool B, typename T = void> struct hb_enable_if {};
template <typename T> struct hb_enable_if<true, T> { typedef T type; };
#define hb_enable_if(Cond) typename hb_enable_if<(Cond)>::type* = nullptr
struct {
	template <typename T, hb_enable_if (std::is_integral<T>::value && sizeof (T) <= sizeof (uint32_t))> int f(const T &) const { return 1; }
	template <typename T, hb_enable_if (std::is_integral<T>::value && sizeof (T) > sizeof (uint32_t))> int f(const T &) const { return 2; }
	template <typename T, hb_enable_if (std::is_floating_point<T>::value)> int f(const T &) const { return 3; }
} static const ff;
int main() { printf("%d %d %d\n", ff.f(1), ff.f(1L), ff.f(1.0)); }
