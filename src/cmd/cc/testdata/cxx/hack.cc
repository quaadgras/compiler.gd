#include <cstdio>
#include <cstdlib>
#include <cstring>
struct Row { int len; unsigned char next[1]; };
template <class T> struct TRow { T a; T next[1]; };
struct Tab { int n; int rows; char data[1]; };
struct P { int n; const char *s[1]; };
int main() {
	Tab *t = (Tab *)malloc(sizeof(Tab) + 64);
	t->n = 3; t->rows = 8;
	for (int i = 0; i < 64; i++) t->data[i] = i;
	TRow<unsigned char> *r = (TRow<unsigned char> *)(t->data + 2 * t->rows);
	int s = 0;
	for (int i = 0; i < 5; i++) s = s * 7 + r->next[i];
	TRow<unsigned short> *q = (TRow<unsigned short> *)(t->data + 8);
	for (int i = 0; i < 3; i++) s += q->next[i];
	P *p = (P *)malloc(sizeof(P) + 3 * sizeof(char *));
	const char *w[] = {"a", "b", "c", "d"};
	for (p->n = 0; p->n < 4; p->n++) p->s[p->n] = w[p->n];
	for (int i = 0; i < p->n; i++) printf("%s", p->s[i]);
	Row one{1, {5}};
	int k = 0;
	printf(" %d %d %d\n", s, one.next[k], (&t->data[3])[1]);
}
