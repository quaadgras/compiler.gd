#include <cstdint>
#include <cstdio>
inline uint64_t twice(uint64_t x) { return 2 * x; }
inline uint64_t thrice(uint64_t x) { return 3 * x; }
typedef uint64_t (*hash_t)(uint64_t);
template <typename V, hash_t H = twice>
struct Table { V at(V x) { return (V)H((uint64_t)x); } };
int main() {
	Table<int> a;
	Table<int, thrice> b;
	printf("%d %d\n", a.at(5), b.at(5));
}
