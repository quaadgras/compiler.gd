#include <cstdio>
#include <map>
#include <memory>
#include <mutex>
#include <string>
#include <unordered_map>
#include <utility>
struct C {
	static inline auto lock = std::mutex();
	static inline auto cache = std::unordered_map<int, std::unique_ptr<std::string>>();
	static int get(int k) {
		auto g = std::lock_guard<std::mutex>(lock);
		auto f = cache.find(k);
		if (f != cache.end()) return (int)f->second->size();
		cache.insert({k, std::make_unique<std::string>(k, 'x')});
		return -1;
	}
};
int main() {
	printf("%d %d\n", C::get(4), 0);
	printf("%d\n", C::get(4));
	std::map<std::string, std::unique_ptr<int>> m;
	m.insert(std::make_pair("a", std::make_unique<int>(3)));
	m.emplace("b", std::make_unique<int>(4));
	m["c"] = std::make_unique<int>(5);
	for (auto &[k, v] : m) printf("%s%d ", k.c_str(), *v);
	std::pair<std::string, int *> p("x", nullptr), q{"y", 0};
	p = {"z", nullptr};
	std::pair<const std::string, int> r = std::make_pair("lit", 3);
	printf("%s %s %s\n", p.first.c_str(), q.first.c_str(), r.first.c_str());
}
