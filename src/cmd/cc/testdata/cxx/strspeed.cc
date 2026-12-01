#include <algorithm>
#include <cstdio>
#include <map>
#include <string>
#include <string_view>
#include <vector>
// Characters are in the order of unsigned char; what is moved without
// being asked; a string that grows.
struct Pod { int a; double b; const char *c; };
struct Loud {
	int v;
	static int moves;
	Loud(int v = 0) : v(v) {}
	Loud(const Loud &o) : v(o.v) {}
	Loud(Loud &&o) noexcept : v(o.v) { o.v = -1; moves++; }
	Loud &operator=(const Loud &o) { v = o.v; return *this; }
	~Loud() {}
};
int Loud::moves;
int main() {
	std::string hi = "\xe9z", lo = "az";
	printf("%d %d %d\n", hi < lo, hi.compare(lo) > 0, std::string_view(hi) < std::string_view(lo));
	std::wstring w = L"abc";
	printf("%d %d\n", w < L"abd", w.compare(L"ab") > 0);
	std::map<std::string, int> m;
	for (int i = 0; i < 300; i++)
		m[std::string(1, (char)('a' + i * 7 % 26)) + std::to_string(i * 37 % 300)] += i;
	long long sum = 0;
	int k = 0;
	for (auto &e : m)
		sum = sum * 31 + e.second + e.first.size() + k++;
	printf("%lld %d\n", sum, (int)m.size());
	std::vector<Pod> v;
	for (int i = 0; i < 40; i++)
		v.insert(v.begin() + v.size() / 2, Pod{i, i / 2.0, i % 2 ? "odd" : "even"});
	v.erase(v.begin() + 3, v.begin() + 9);
	v.push_back(v[2]);
	std::vector<Pod> u(v), x;
	x = u;
	for (auto &p : x)
		printf("%d%c ", p.a, p.c[0]);
	printf("%d %d\n", (int)x.size(), (int)u.size());
	std::vector<Loud> l;
	for (int i = 0; i < 10; i++)
		l.insert(l.begin(), Loud(i));
	l.erase(l.begin() + 1);
	for (auto &e : l)
		printf("%d ", e.v);
	printf("%d\n", Loud::moves > 0);
	std::vector<bool> flags;
	std::vector<int *> ptrs;
	static int nums[5] = {1, 2, 3, 4, 5};
	for (int &n : nums)
		ptrs.insert(ptrs.begin(), &n);
	ptrs.erase(ptrs.begin() + 2);
	for (int *p : ptrs)
		printf("%d ", *p);
	std::string s;
	for (int i = 0; i < 100000; i++)
		s += "ab";
	s.append(s, 0, 5);
	s += s;
	printf("%d %c\n", (int)s.size(), s[99999]);
	char buf[4] = {};
	std::string("hello").copy(buf, 3, 1);
	printf("%s %d\n", buf, std::char_traits<char>::lt('a', '\xe9'));
}
