// A library that dlopen loads, called through the pointers that dlsym
// gives (runtime/cdl.go, internal/c23/dl_linux_amd64.go): the arguments
// are integers and pointers to the program's memory, which the library
// reads and writes.
#include <dlfcn.h>
#include <stdio.h>
#include <string.h>

typedef unsigned long uLong;
typedef unsigned long (*crc_fn)(unsigned long, const unsigned char *, unsigned int);
typedef unsigned long (*bound_fn)(unsigned long);
typedef int (*compress_fn)(unsigned char *, unsigned long *, const unsigned char *, unsigned long, int);
typedef int (*uncompress_fn)(unsigned char *, unsigned long *, const unsigned char *, unsigned long);

int main(void) {
	void *h = dlopen("libz.so.1", RTLD_NOW);
	if (!h) {
		printf("dlopen: %s\n", dlerror());
		return 1;
	}
	crc_fn crc = (crc_fn)dlsym(h, "crc32");
	crc_fn adler = (crc_fn)dlsym(h, "adler32");
	bound_fn bound = (bound_fn)dlsym(h, "compressBound");
	compress_fn comp = (compress_fn)dlsym(h, "compress2");
	uncompress_fn uncomp = (uncompress_fn)dlsym(h, "uncompress");
	if (!crc || !adler || !bound || !comp || !uncomp) {
		printf("dlsym: %s\n", dlerror());
		return 1;
	}
	const char *text = "hello, world, hello, world, hello, world";
	unsigned int n = (unsigned int)strlen(text);
	printf("crc32 %08lx adler32 %08lx bound %lu\n",
	       crc(0, (const unsigned char *)text, n),
	       adler(1, (const unsigned char *)text, n),
	       bound(n));
	unsigned char packed[128], unpacked[128];
	unsigned long plen = sizeof packed, ulen = sizeof unpacked;
	int r = comp(packed, &plen, (const unsigned char *)text, n, 9);
	int r2 = uncomp(unpacked, &ulen, packed, plen);
	printf("compress %d (%lu bytes) uncompress %d (%lu bytes) same %d\n",
	       r, plen, r2, ulen, ulen == n && memcmp(unpacked, text, n) == 0);
	void *missing = dlopen("libnosuch.so.3", RTLD_NOW);
	printf("missing %d: %s\n", missing == NULL, dlerror() != NULL ? "error" : "none");
	printf("dlclose %d\n", dlclose(h));
	return 0;
}
