#include <cstdio>
#include <string>
// A union copied whole, whose member has a union inside: the copy's is
// its own (a bison parser's stack of values).
struct Node { int n; };
union Value {
	struct {
		int line;
		union { const std::string *string; int i; double d; };
		Node *symbol;
	} lex;
	struct {
		int line;
		union { Node *node; const std::string *name; };
		union { Node *type; double w; };
	} interm;
};
Value yylval;
void token(const std::string *s, int line) {
	yylval.lex.line = line;
	yylval.lex.string = s;
}
int main() {
	std::string a = "a", b = "b", c = "c";
	Value stack[6];
	Value *sp = stack;
	token(&a, 1);
	*++sp = yylval;
	token(&b, 2);
	*++sp = yylval;
	yylval.lex.i = 7;
	*++sp = yylval;
	token(&c, 3);
	printf("%s %s %d %s\n", sp[-2].lex.string->c_str(), sp[-1].lex.string->c_str(), sp[0].lex.i, yylval.lex.string->c_str());
	Node n{4}, m{5};
	Value v;
	v.interm.node = &n;
	v.interm.type = &m;
	Value w = v;
	w.interm.node = &m;
	w.interm.w = 2;
	Value x = w;
	x.interm.w = 3;
	printf("%d %d %d %g %g\n", v.interm.node->n, v.interm.type->n, w.interm.node->n, w.interm.w, x.interm.w);
}
