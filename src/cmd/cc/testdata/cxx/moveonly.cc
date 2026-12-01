#include <algorithm>
#include <cstdio>
#include <functional>
#include <memory>
#include <numeric>
#include <type_traits>
#include <vector>
// The algorithms move what can only be moved.
typedef std::unique_ptr<int> P;
struct Get { int &operator()(int &x) const { return x; } };
int main() {
	std::vector<P> v;
	for (int i = 0; i < 40; i++)
		v.push_back(std::make_unique<int>(i * 7 % 40));
	auto less = [](const P &a, const P &b) { return *a < *b; };
	std::sort(v.begin(), v.end(), less);
	std::reverse(v.begin(), v.end());
	std::stable_sort(v.begin(), v.end(), less);
	std::rotate(v.begin(), v.begin() + 5, v.end());
	v.erase(std::remove_if(v.begin(), v.end(), [](const P &p) { return *p % 3 == 0; }), v.end());
	v.erase(std::unique(v.begin(), v.end(), [](const P &a, const P &b) { return *a / 2 == *b / 2; }), v.end());
	std::partition(v.begin(), v.end(), [](const P &p) { return *p > 20; });
	std::make_heap(v.begin(), v.end(), less);
	std::pop_heap(v.begin(), v.end(), less);
	std::sort_heap(v.begin(), v.end() - 1, less);
	std::nth_element(v.begin(), v.begin() + 3, v.end(), less);
	std::sort(v.begin(), v.end(), less);
	std::iter_swap(v.begin(), v.begin() + 1);
	std::vector<P> w(v.size());
	std::move(v.begin(), v.end(), w.begin());
	std::swap_ranges(w.begin(), w.begin() + 2, w.end() - 2);
	for (auto &p : w)
		printf("%d ", *p);
	int n = 1;
	std::invoke(Get(), n) = 5;
	printf("%d %d\n", n, std::is_same<std::invoke_result_t<Get, int &>, int &>::value);
}
