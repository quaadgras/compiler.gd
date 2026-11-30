#include <algorithm>
#include <cstdio>
#include <string>
#include <unordered_map>
#include <vector>
int main() {
	std::unordered_multimap<std::string, int> m;
	for (int i = 0; i < 20; i++) m.insert({std::string(1, 'a' + i % 5), i});
	m.emplace("z", 99);
	printf("%zu %zu %zu\n", m.size(), m.count("b"), m.count("q"));
	auto r = m.equal_range("c");
	std::vector<int> v;
	for (auto it = r.first; it != r.second; ++it) v.push_back(it->second);
	std::sort(v.begin(), v.end());
	for (int x : v) printf("%d ", x);
	printf("%zu\n", m.erase("c"));
	m.erase(m.find("z"));
	int sum = 0, n = 0;
	for (const auto &[k, x] : m) { sum += x; n++; }
	printf("%d %d %d\n", sum, n, m.find("c") == m.end());
	auto c = m;
	m.clear();
	printf("%zu %d\n", c.size(), m.empty());
}
