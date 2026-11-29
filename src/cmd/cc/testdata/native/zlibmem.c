// Memory that a native library owns, reached through what it returns
// and what it writes into the program's structs.
#include <dlfcn.h>
#include <stdio.h>
#include <string.h>

typedef struct {
	const unsigned char *next_in;
	unsigned int avail_in;
	unsigned long total_in;
	unsigned char *next_out;
	unsigned int avail_out;
	unsigned long total_out;
	const char *msg;
	void *state;
	void *zalloc, *zfree, *opaque;
	int data_type;
	unsigned long adler, reserved;
} z_stream;

typedef const char *(*version_fn)(void);
typedef int (*init_fn)(z_stream *, int, const char *, int);
typedef int (*inflate_init_fn)(z_stream *, const char *, int);
typedef int (*step_fn)(z_stream *, int);
typedef int (*end_fn)(z_stream *);

int main(void) {
	void *h = dlopen("libz.so.1", RTLD_NOW);
	if (!h) {
		printf("dlopen: %s\n", dlerror());
		return 1;
	}
	version_fn version = (version_fn)dlsym(h, "zlibVersion");
	init_fn deflate_init = (init_fn)dlsym(h, "deflateInit_");
	step_fn deflate = (step_fn)dlsym(h, "deflate");
	end_fn deflate_end = (end_fn)dlsym(h, "deflateEnd");
	inflate_init_fn inflate_init = (inflate_init_fn)dlsym(h, "inflateInit_");
	step_fn inflate = (step_fn)dlsym(h, "inflate");
	end_fn inflate_end = (end_fn)dlsym(h, "inflateEnd");

	const char *v = version();
	printf("version starts with 1.: %d, first byte %c, length > 2: %d\n", strncmp(v, "1.", 2) == 0, v[0], strlen(v) > 2);
	char copy[32];
	strncpy(copy, v, sizeof copy - 1);
	copy[sizeof copy - 1] = 0;
	printf("copy matches: %d\n", strcmp(copy, v) == 0);

	const char *text = "native memory, native memory, native memory";
	unsigned char out[128];
	z_stream z;
	memset(&z, 0, sizeof z);
	int r = deflate_init(&z, 9, v, (int)sizeof z);
	z.next_in = (const unsigned char *)text;
	z.avail_in = (unsigned int)strlen(text);
	z.next_out = out;
	z.avail_out = sizeof out;
	int r2 = deflate(&z, 4 /* Z_FINISH */);
	printf("deflateInit %d, state set %d, deflate %d, %lu -> %lu bytes\n", r, z.state != NULL, r2, z.total_in, z.total_out);
	printf("deflateEnd %d\n", deflate_end(&z));

	unsigned char bad[16] = {1, 2, 3, 4, 5, 6, 7, 8};
	unsigned char back[64];
	memset(&z, 0, sizeof z);
	r = inflate_init(&z, v, (int)sizeof z);
	z.next_in = bad;
	z.avail_in = sizeof bad;
	z.next_out = back;
	z.avail_out = sizeof back;
	r2 = inflate(&z, 0);
	printf("inflateInit %d, inflate %d, msg: %s\n", r, r2, z.msg ? z.msg : "(none)");
	printf("inflateEnd %d\n", inflate_end(&z));
	return 0;
}
