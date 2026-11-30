#include <cstdio>
#include <set>
struct Less { bool operator()(int a, int b) const { return a > b; } };
int main() {
	std::multiset<int, Less> s;
	for (int i : {3, 1, 2, 3}) s.insert(i);
	std::multiset<int, Less>::iterator it = s.begin();
	const std::multiset<int, Less>::iterator ear = s.begin();
	printf("%d\n", *ear);
	s.erase(ear);
	it = s.begin();
	s.erase(it);
	printf("%zu %d\n", s.size(), *s.begin());
	std::set<int> t = {1, 2, 3};
	const std::set<int>::iterator c = t.begin();
	t.erase(c);
	t.erase(t.cbegin());
	printf("%zu\n", t.size());
}
