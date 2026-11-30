#include <algorithm>
#include <cstdio>
#include <functional>
#include <memory>
#include <string>
#include <vector>
int main() {
	std::vector<int> v{3, 1, 4, 1, 5, 9, 2, 6};
	std::make_heap(v.begin(), v.end());
	printf("%d\n", v[0]);
	std::pop_heap(v.begin(), v.end());
	printf("%d %d\n", v.back(), v.front());
	v.pop_back();
	v.push_back(7);
	std::push_heap(v.begin(), v.end());
	printf("%d\n", v.front());
	std::sort_heap(v.begin(), v.end());
	for (int x : v) printf("%d ", x);
	auto gt = [](int a, int b) { return a > b; };
	std::make_heap(v.begin(), v.end(), gt);
	std::pop_heap(v.begin(), v.end(), gt);
	printf("%d %d\n", v.back(), v.front());
	std::sort(v.begin(), v.end());
	auto it = std::partition(v.begin(), v.end(), [](int x) { return x % 2 == 0; });
	printf("%d\n", (int)(it - v.begin()));
	for (auto i = v.begin(); i != it; ++i) printf("%d ", *i);
	std::sort(v.begin(), v.end());
	printf("%d %d\n", std::is_sorted(v.begin(), v.end()), (int)(std::adjacent_find(v.begin(), v.end()) - v.begin()));
	std::vector<std::shared_ptr<std::string>> sp;
	for (auto s : {"b", "a", "d", "c"}) sp.push_back(std::make_shared<std::string>(s));
	auto cmp = [](const std::shared_ptr<std::string> &a, const std::shared_ptr<std::string> &b) { return *a < *b; };
	std::make_heap(sp.begin(), sp.end(), cmp);
	while (!sp.empty()) { std::pop_heap(sp.begin(), sp.end(), cmp); printf("%s", sp.back()->c_str()); sp.pop_back(); }
	printf("\n");
}
