#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <cstddef>
#include <stdint.h>
struct hframe { const unsigned *ecode; const unsigned *sp[2]; size_t length, back, tsize; unsigned rdepth, gft; unsigned t32[4]; unsigned char a, b, c[2]; unsigned occu[1];
 const unsigned *eptr, *sm, *mark, *rlu; unsigned cr, cl; size_t lgo, ot; size_t ov[131072]; };
extern void *(*mal)(size_t);
static unsigned buf[8] = {1, 2, 3, 4, 5, 6, 7, 8};
struct md { hframe *frames; size_t size; };
static int run(md *m, int depth, size_t fs) {
	hframe *F, *N = 0, *top; int rc = 0; size_t copy = fs - offsetof(hframe, eptr);
	F = m->frames; top = (hframe *)((char *)F + m->size);
	F->rdepth = 0; F->eptr = F->sm = buf; F->mark = 0; F->ecode = buf;
	goto NEW;
REC:
	N = (hframe *)((char *)F + fs);
	if ((hframe *)((char *)N + fs) >= top) { hframe *n; size_t used = (char *)N - (char *)m->frames, ns = m->size * 2; n = (hframe *)mal(ns); memcpy(n, m->frames, used); N = (hframe *)((char *)n + used); F = (hframe *)((char *)N - fs); free(m->frames); m->frames = n; m->size = ns; top = (hframe *)((char *)n + ns); }
	memcpy((char *)N + offsetof(hframe, eptr), (char *)F + offsetof(hframe, eptr), copy);
	N->rdepth = F->rdepth + 1; F = N;
NEW:
	F->back = fs; F->ecode = buf + 1; rc += *F->eptr; F->eptr = buf + F->rdepth % 8; F->ov[0] = F->rdepth;
	if ((int)F->rdepth < depth) goto REC;
	while (F->rdepth > 0) { F = (hframe *)((char *)F - F->back); rc += F->ov[0] + *F->eptr; }
	return rc;
}
static void *my(size_t n) { return malloc(n); }
void *(*mal)(size_t) = my;
int main() { md m; m.size = 2048; m.frames = (hframe *)mal(m.size); memset((char *)m.frames + offsetof(hframe, ov), 0xff, 16); size_t fs = offsetof(hframe, ov) + 16; printf("%d\n", run(&m, 5, fs)); printf("%d\n", run(&m, 300, fs)); }
