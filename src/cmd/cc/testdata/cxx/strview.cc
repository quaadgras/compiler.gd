#include <cstdio>
#include <string>
#include <string_view>
#include <atomic>
#include <cstdint>
#include <sstream>
#include <type_traits>
template <class T> struct Al { typedef T value_type; Al() {} template <class U> Al(const Al<U> &) {} T *allocate(size_t n) { return (T *)::operator new(n * sizeof(T)); } void deallocate(T *p, size_t) { ::operator delete(p); } template <class U> struct rebind { typedef Al<U> other; }; bool operator==(const Al &) const { return true; } bool operator!=(const Al &) const { return false; } };
typedef std::basic_string<char, std::char_traits<char>, Al<char>> S2;
int main() {
	std::string_view v = "view";
	std::string s = "a";
	s += v;
	s.append(v);
	S2 t("tee");
	s = t;
	std::string_view w = s;
	printf("%s %zu\n", s.c_str(), w.size());
	s = v;
	s += t;
	s += 'c';
	s += "lit";
	s = "x" + s;
	printf("%s %zu\n", s.c_str(), s.find(v, 1));
	s.replace(1, 4, v);
	printf("%s\n", s.c_str());
	S2 u("needle in a"); size_t i = u.find(std::string_view("in"), 0); printf("%zu\n", i);
	std::atomic<intptr_t> b{0}; std::atomic<long> l{0}; intptr_t e = 0; long f = 0; int x;
	printf("%d %d\n", b.compare_exchange_strong(e, reinterpret_cast<intptr_t>(&x), std::memory_order_relaxed), l.compare_exchange_strong(f, 5));
	printf("%d\n", (int *)b.load() == &x);
	std::stringstream ss;
	ss << "n" << 5 << ' ' << 2.5 << std::hex << 255;
	printf("%s\n", ss.str().c_str());
	std::string a1; double d; ss >> a1 >> d; printf("%s %g\n", a1.c_str(), d);
	ss.clear(); ss.str({}); ss.write("abc", 3); ss.seekg(0, std::stringstream::end); printf("%ld\n", (long)ss.tellg()); ss.seekg(0, std::stringstream::beg); char bb[4] = {}; ss.read(bb, 3); printf("%s\n", bb);
	if constexpr (!std::is_trivially_destructible<int>()) printf("no\n"); else printf("yes\n");
	printf("%zu\n", (size_t)__STDCPP_DEFAULT_NEW_ALIGNMENT__);
}
