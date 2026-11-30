// Calls of native functions whose arguments and result are integers,
// floats and pointers are made with the arguments as they are passed,
// not as reflect's values (internal/c23's callWords): each kind, where
// the convention has it, in a register or, past the sixth integer, on
// the stack; and a variadic one, which is called as before.
#include <dlfcn.h>
#include <stdio.h>
#include <string.h>

typedef double (*fma_fn)(double, double, double);
typedef float (*ldexpf_fn)(float, int);
typedef float (*fmaf_fn)(float, float, float);
typedef int (*abs_fn)(int);
typedef long long (*llabs_fn)(long long);
typedef int (*toupper_fn)(int);
typedef unsigned long (*strlen_fn)(const char *);
typedef char *(*strchr_fn)(const char *, int);
typedef int (*memcmp_fn)(const void *, const void *, unsigned long);
typedef long (*strtol_fn)(const char *, char **, int);
typedef double (*strtod_fn)(const char *, char **);
typedef int (*snprintf_fn)(char *, unsigned long, const char *, ...);
typedef int (*isdigit_fn)(int);
// Seven arguments: the last is on the stack.
typedef int (*getnameinfo_fn)(const void *, unsigned, char *, unsigned, char *, unsigned, int);
typedef double (*frexp_fn)(double, int *);
typedef void (*swab_fn)(const void *, void *, long);

struct sockaddr_in4 {
	unsigned short family;
	unsigned short port;
	unsigned char addr[4];
	unsigned char zero[8];
};

int main(void) {
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc)
		libc = dlopen("libc.so", RTLD_NOW);
	void *libm = dlopen("libm.so.6", RTLD_NOW);
	if (!libm)
		libm = libc;
	fma_fn fma = (fma_fn)dlsym(libm, "fma");
	ldexpf_fn ldexpf = (ldexpf_fn)dlsym(libm, "ldexpf");
	fmaf_fn fmaf = (fmaf_fn)dlsym(libm, "fmaf");
	frexp_fn frexp = (frexp_fn)dlsym(libm, "frexp");
	abs_fn abs = (abs_fn)dlsym(libc, "abs");
	llabs_fn llabs = (llabs_fn)dlsym(libc, "llabs");
	toupper_fn toupper = (toupper_fn)dlsym(libc, "toupper");
	isdigit_fn isdigit = (isdigit_fn)dlsym(libc, "isdigit");
	strlen_fn strlen_ = (strlen_fn)dlsym(libc, "strlen");
	strchr_fn strchr_ = (strchr_fn)dlsym(libc, "strchr");
	memcmp_fn memcmp_ = (memcmp_fn)dlsym(libc, "memcmp");
	strtol_fn strtol = (strtol_fn)dlsym(libc, "strtol");
	strtod_fn strtod = (strtod_fn)dlsym(libc, "strtod");
	snprintf_fn snprintf_ = (snprintf_fn)dlsym(libc, "snprintf");
	getnameinfo_fn getnameinfo = (getnameinfo_fn)dlsym(libc, "getnameinfo");
	swab_fn swab = (swab_fn)dlsym(libc, "swab");

	printf("fma %g\n", fma(2.5, 4.0, -1.25));
	printf("ldexpf %g\n", (double)ldexpf(1.5f, 4));
	printf("fmaf %g\n", (double)fmaf(1.5f, -2.0f, 0.25f));
	int e = 0;
	double m = frexp(48.0, &e);
	printf("frexp %g %d\n", m, e);
	printf("abs %d %lld\n", abs(-7), llabs(-5000000000LL));
	printf("toupper %c isdigit %d %d\n", toupper('q'), isdigit('7') != 0, isdigit('x') != 0);
	const char *s = "hello, native";
	printf("strlen %lu strchr %s\n", strlen_(s), strchr_(s, ','));
	printf("strchr none %d\n", strchr_(s, 'z') == 0);
	printf("memcmp %d %d\n", memcmp_("abc", "abd", 3) < 0, memcmp_("abc", "abc", 3));
	char *end = 0;
	long v = strtol("-1234xyz", &end, 10);
	printf("strtol %ld %s\n", v, end);
	printf("strtod %g\n", strtod("6.25e2", 0));
	char buf[64];
	int n = snprintf_(buf, sizeof buf, "%d %s %g", 42, "var", 1.5);
	printf("snprintf %d %s\n", n, buf);
	struct sockaddr_in4 sa;
	memset(&sa, 0, sizeof sa);
	sa.family = 2;
	sa.port = 0x5000; // 80, in network order
	sa.addr[0] = 127, sa.addr[3] = 1;
	char host[64], serv[32];
	int r = getnameinfo(&sa, sizeof sa, host, sizeof host, serv, sizeof serv, 1 | 2);
	printf("getnameinfo %d %s %s\n", r, host, serv);
	char in[4] = {'a', 'b', 'c', 'd'}, out[5] = {0};
	swab(in, out, 4);
	printf("swab %s\n", out);
	// The same function many times: one function is made for it.
	long sum = 0;
	for (int i = 0; i < 1000; i++)
		sum += abs(i - 500);
	printf("sum %ld\n", sum);
	return 0;
}
