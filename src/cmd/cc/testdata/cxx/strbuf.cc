#include <cstdio>
#include <cstring>
#include <string>
#include <vector>
// Bytes in a class that has a string or a vector in it.
struct Params {
	std::string name;
	int swizzle[4];
	char buf[32];
	std::vector<int> v;
	unsigned char tail[16];
	Params() : swizzle{0, 1, 2, 3} { memset(buf, 0, sizeof buf); memset(tail, 'x', sizeof tail); }
};
struct Set { Params p[3]; char end[8]; };
struct Comp { Params params; bool init(const Params &p) { params = p; return true; } };
int main() {
	Params *p = new Params;
	snprintf(p->buf, sizeof p->buf, "%s-%d", "abc", 5);
	p->name = "name";
	p->v = {1, 2};
	strcat(p->buf, "!");
	memcpy(p->tail, "hello", 6);
	Comp *c = new Comp;
	c->init(*p);
	printf("%s %s %d %d %s\n", c->params.name.c_str(), c->params.buf, c->params.swizzle[3], (int)c->params.v.size(), c->params.tail);
	Set *s = new Set;
	for (auto &q : s->p) {
		q = *p;
		sprintf(q.buf, "%d", (int)(&q - s->p));
		memmove(q.tail + 1, q.tail, 10);
	}
	strcpy(s->end, "end");
	for (auto &q : s->p)
		printf("%s %s %s\n", q.name.c_str(), q.buf, q.tail);
	printf("%s %d\n", s->end, memcmp(s->p[0].tail, s->p[1].tail, 16));
	std::vector<Params> many(4);
	for (auto &q : many)
		sprintf(q.buf, "v%d", (int)(&q - &many[0]));
	many.push_back(*p);
	for (auto &q : many)
		printf("%s ", q.buf);
	printf("\n");
	delete c;
	delete p;
	delete s;
}
