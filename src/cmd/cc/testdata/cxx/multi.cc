#include <cstdio>
#include <map>
#include <set>
#include <string>
#include <numeric>
#include <functional>
#include <vector>
#include <atomic>
int main() {
	std::multimap<int, int> m;
	m.emplace(std::make_pair(2, 20));
	m.emplace(1, 10);
	m.insert(std::make_pair(2, 21));
	m.insert({3, 30});
	for (auto &p : m) printf("%d=%d ", p.first, p.second);
	printf("%zu\n", m.count(2));
	auto r = m.equal_range(2);
	for (auto it = r.first; it != r.second; ++it) printf("%d ", it->second);
	auto it = m.find(2);
	m.erase(it);
	printf("%zu %d\n", m.size(), m.find(2)->second);
	for (auto i = m.begin(); i != m.end(); i = m.erase(i)) printf("%d ", i->first);
	printf("%d\n", m.empty());
	std::multiset<std::string> s;
	std::multiset<std::string>::iterator si = s.insert("b");
	s.insert("a"); s.insert("b");
	printf("%s %zu\n", si->c_str(), s.count("b"));
	s.erase(si);
	size_t sn = s.size(); printf("%zu %zu\n", sn, s.erase("a"));
	std::set<int> t; auto p = t.insert(4); printf("%d %d\n", p.second, t.insert(4).second);
	std::vector<int> v{1, 2, 3, 4}, o(4);
	std::exclusive_scan(v.begin(), v.end(), o.begin(), 10);
	for (int i : o) printf("%d ", i);
	std::exclusive_scan(v.begin(), v.end(), v.begin(), 0, std::plus<int>());
	for (int i : v) printf("%d ", i);
	std::inclusive_scan(o.begin(), o.end(), o.begin());
	for (int i : o) printf("%d ", i);
	printf("%d %d %d\n", std::accumulate(o.begin(), o.end(), 1, std::multiplies<>()), std::minus<int>()(5, 3), std::less<>()(1, 2));
	std::atomic<unsigned char> b{0};
	unsigned char old = std::atomic_exchange(&b, static_cast<unsigned char>(5));
	std::atomic_fetch_add(&b, 2);
	printf("%d %d\n", old, std::atomic_load(&b));
	std::map<int, int> mm{{1, 2}, {3, 4}, {5, 6}};
	mm.erase(mm.begin(), mm.find(5));
	printf("%zu\n", mm.size());
}
