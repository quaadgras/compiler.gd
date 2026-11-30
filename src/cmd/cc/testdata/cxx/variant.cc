#include <cstdio>
#include <string>
#include <variant>
struct A { int x; };
struct V {
	V(const A *a) { value = a; }
	V(const std::string *s) { value = s; }
	const A *a() const { return std::get<const A *>(value); }
	std::variant<const A *, const std::string *> value;
	bool operator==(const V &o) const { return value == o.value; }
};
int main() {
	A a{4};
	std::string s = "str";
	V v(&a), w(&s);
	printf("%d %d %d\n", v.a()->x, std::holds_alternative<const A *>(w.value), v == w);
	V c = w;
	printf("%d %s %zu\n", c == w, (*std::get_if<const std::string *>(&c.value))->c_str(), c.value.index());
	std::variant<int, std::string> z;
	z = std::string("long enough to be allocated somewhere");
	std::variant<int, std::string> y(z);
	z = 7;
	printf("%d %s\n", std::get<int>(z), std::get<std::string>(y).c_str());
}
