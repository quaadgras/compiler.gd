#include <algorithm>
#include <array>
#include <atomic>
#include <cstdio>
#include <iomanip>
#include <list>
#include <memory>
#include <set>
#include <sstream>
#include <type_traits>
#include <vector>
struct Q { unsigned prec : 3; unsigned o : 2; };
struct Ver { int p; int lo; };
static float upd(float &m, int) { m += 1; return m; }
struct Nest { static constexpr size_t SIZE = 32; int type = 1; char lang[4]; char base[SIZE - sizeof type - sizeof lang]; };
struct LP { int *p; operator std::unique_ptr<int>() && { int *q = p; p = nullptr; return std::unique_ptr<int>(q); } int get() const & { return *p; } };
struct PU { unsigned v; operator unsigned() const { return v; } };
enum F { FA = 4, FB = 8 };
void c16(const char16_t *p) { printf("c16 %d\n", (int)*p); }
void c16(const unsigned short *p) { printf("u16 %d\n", (int)*p); }
struct CP { CP(const char16_t *p) : k(1) {} CP(const unsigned short *p) : k(2) {} int k; };
static int take(CP c) { return c.k; }
template <class Fn, class = std::enable_if_t<std::is_invocable_r_v<void, Fn, int &, long &>>> int inv(Fn &&f) { int a = 1; long b = 2; f(a, b); return a + (int)b; }
int main() {
	Q a = {3, 1}, b = {5, 2};
	printf("%d\n", (int)std::max(a.prec, b.prec));
	const std::array vs = {Ver{1, 2}, Ver{3, 4}};
	printf("%zu %d\n", vs.size(), vs[1].lo);
	std::list<int> l{1, 2}, m{3, 4, 5};
	l.insert(l.end(), m.begin(), m.end());
	for (int x : l) printf("%d ", x);
	float cl = 0, cur = 2.5f;
	float up2 = upd(cl = cur, 1); printf("%g %g\n", up2, cl);
	int n = 4; int &rn = ++n; rn += 2; int &rq = (n = 9); rq++; printf("%d\n", n);
	printf("%zu %zu\n", sizeof(Nest), sizeof(Nest::base));
	LP lp{new int(5)}; printf("%d\n", lp.get()); std::unique_ptr<int> up = std::move(lp); printf("%d %d\n", *up, lp.p == nullptr);
	PU pu{3}; printf("%u %d\n", pu | FA, pu == FB);
	char16_t buf[3] = {7, 8, 9}; char16_t *pb = buf; unsigned short us[2] = {5, 6}; c16(pb + 1); c16(us); printf("%d %d\n", take(pb + (2 - 1)), take(us));
	printf("%d\n", inv([&](int &x, long &y) { x = 10; y = 20; }));
	std::atomic<int *> ap{&n}; printf("%d\n", *ap);
	std::set<std::unique_ptr<int>> su; su.insert(std::make_unique<int>(3)); printf("%zu\n", su.size());
	std::ostringstream os; os << std::left << std::setw(5) << 12 << "|" << std::right << std::setw(5) << 3 << "|"; printf("%s\n", os.str().c_str());
	struct TV : std::vector<int> { using std::vector<int>::vector; }; TV t1{1, 2}, t2{1, 2}; printf("%d %d\n", t1 == t2, t1 != t2);
}
