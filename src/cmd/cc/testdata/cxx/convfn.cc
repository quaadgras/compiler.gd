#include <atomic>
#include <cstdio>
#include <list>
#include <map>
#include <string>
struct FV { int k; FV(int) : k(1) {} FV(unsigned) : k(2) {} FV(long) : k(3) {} FV(unsigned long) : k(4) {} FV(float) : k(5) {} FV(double) : k(6) {} FV(const char *) : k(7) {} FV(const std::string &) : k(8) {} FV(bool) : k(9) {} };
namespace J { std::string v(int x) { return "int"; } namespace { std::string v(double d, bool b) { return "db"; } } std::string v(double d, unsigned u) { return v(d, u > 0); } std::string v(bool b) { return "b"; } std::string w() { return v(1.5, true) + v(true) + v(3); } }
struct EC { int c; operator int &() { return c; } operator const int &() const { return c; } };
static void inc(int &x) { x++; }
int main() {
	std::atomic<unsigned> a{1}; std::atomic<float> f{1};
	printf("%d %d\n", FV(a).k, FV(f).k);
	printf("%s\n", J::w().c_str());
	EC e{5}; inc(e); printf("%d\n", e.c);
	std::map<int, std::string> m{{1, "a"}}, n{{1, "a"}}, o{{1, "b"}}; printf("%d %d %d\n", m == n, m != o, m < o);
	std::list<int> l{1, 2}, k{1, 2}; printf("%d\n", l == k);
	std::string s; const char *t = "abc"; s.assign(t, t + 2); printf("%s\n", s.c_str());
}
