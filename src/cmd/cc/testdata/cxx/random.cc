#include <cstdio>
#include <random>
int main() {
	std::mt19937 m;
	std::mt19937_64 m64(5);
	printf("%lu %lu\n", (unsigned long)m(), (unsigned long)m64());
	m.seed(1234);
	std::uniform_int_distribution<int> d(-3, 900);
	std::uniform_real_distribution<float> f(0.0f, 2.0f);
	std::uniform_real_distribution<double> g(1, 5);
	std::normal_distribution<float> n(1, 3);
	for (int i = 0; i < 5; i++) { int a = d(m); float b = f(m); double c = g(m); float h = n(m); int k = d(m64); printf("%d %g %.12g %g %d\n", a, b, c, h, k); }
	std::default_random_engine e(7);
	int a = d(e); float b = f(e); printf("%d %g\n", a, b);
	for (int i = 0; i < 1000; i++) m();
	printf("%lu\n", (unsigned long)m());
}
