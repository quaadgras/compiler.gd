// Native code that calls the program's functions back: libc's qsort,
// given a comparison as an argument, and zlib, given an allocator in the
// members of a z_stream, which it calls from deflateInit_ and deflate
// (runtime/cnative.go, internal/c23/dl_linux_amd64.go). And the other
// way: zlib's own allocator, which deflateInit_ puts in the z_stream,
// called by the program; and the comparison, which a callback returns.
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef void *(*alloc_func)(void *opaque, unsigned items, unsigned size);
typedef void (*free_func)(void *opaque, void *address);

typedef struct {
	const unsigned char *next_in;
	unsigned avail_in;
	unsigned long total_in;
	unsigned char *next_out;
	unsigned avail_out;
	unsigned long total_out;
	const char *msg;
	void *state;
	alloc_func zalloc;
	free_func zfree;
	void *opaque;
	int data_type;
	unsigned long adler;
	unsigned long reserved;
} z_stream;

typedef int (*init_fn)(z_stream *, int, const char *, int);
typedef int (*deflate_fn)(z_stream *, int);
typedef int (*end_fn)(z_stream *);
typedef const char *(*version_fn)(void);
typedef int (*cmp_fn)(const void *, const void *);
typedef void (*qsort_fn)(void *, size_t, size_t, cmp_fn);

struct counts {
	int allocs, frees;
	long bytes;
};

static void *my_alloc(void *opaque, unsigned items, unsigned size) {
	struct counts *c = opaque;
	c->allocs++;
	c->bytes += (long)items * size;
	return calloc(items, size);
}

static void my_free(void *opaque, void *p) {
	struct counts *c = opaque;
	c->frees++;
	free(p);
}

static int calls;

static int by_value(const void *a, const void *b) {
	calls++;
	int x = *(const int *)a, y = *(const int *)b;
	return (x > y) - (x < y);
}

static int by_name(const void *a, const void *b) {
	calls++;
	return strcmp(*(const char *const *)a, *(const char *const *)b);
}

static cmp_fn choose(int names) { return names ? by_name : by_value; }

typedef int (*create_fn)(unsigned long *, const void *, void *(*)(void *), void *);
typedef int (*join_fn)(unsigned long, void **);

static volatile int go;

// What a thread of libc's runs, given what only native code keeps: the
// program has no pointer to it, and collects meanwhile (retain, in
// internal/c23/dl_linux_amd64.go).
static void *kept(void *arg) {
	while (!go)
		;
	long *v = arg;
	long *r = malloc(sizeof *r);
	*r = v[0] + v[99];
	return r;
}

// What a thread of libc's runs: native code's, with no M of Go's.
static void *worker(void *arg) {
	long *n = arg;
	long s = 0;
	for (long i = 1; i <= *n; i++)
		s += i;
	long *r = malloc(sizeof *r);
	*r = s;
	return r;
}

int main(void) {
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc)
		libc = dlopen("libc.so", RTLD_NOW);
	void *z = dlopen("libz.so.1", RTLD_NOW);
	if (!libc || !z) {
		printf("dlopen: %s\n", dlerror());
		return 1;
	}
	qsort_fn sort = (qsort_fn)dlsym(libc, "qsort");
	version_fn version = (version_fn)dlsym(z, "zlibVersion");
	init_fn init = (init_fn)dlsym(z, "deflateInit_");
	deflate_fn deflate = (deflate_fn)dlsym(z, "deflate");
	end_fn end = (end_fn)dlsym(z, "deflateEnd");
	if (!sort || !version || !init || !deflate || !end) {
		printf("dlsym: %s\n", dlerror());
		return 1;
	}

	int *v = malloc(20 * sizeof *v);
	for (int i = 0; i < 20; i++)
		v[i] = (i * 7919) % 101;
	sort(v, 20, sizeof *v, choose(0));
	int sorted = 1;
	for (int i = 1; i < 20; i++)
		sorted &= v[i - 1] <= v[i];
	printf("sorted %d, first %d, last %d, compared: %d\n", sorted, v[0], v[19], calls > 0);

	const char **names = malloc(5 * sizeof *names);
	names[0] = "pear", names[1] = "apple", names[2] = "fig", names[3] = "kiwi", names[4] = "date";
	sort(names, 5, sizeof *names, choose(1));
	printf("%s %s %s %s %s\n", names[0], names[1], names[2], names[3], names[4]);

	// An allocator of the program's, in the z_stream.
	struct counts *c = calloc(1, sizeof *c);
	z_stream *s = calloc(1, sizeof *s);
	s->zalloc = my_alloc;
	s->zfree = my_free;
	s->opaque = c;
	int r = init(s, 6, version(), sizeof *s);
	printf("deflateInit %d, allocations %d, the allocator kept: %d\n", r, c->allocs, s->zalloc == my_alloc);
	char in[600];
	for (int i = 0; i < 600; i++)
		in[i] = "callback "[i % 9];
	unsigned char out[256];
	s->next_in = (const unsigned char *)in, s->avail_in = sizeof in;
	s->next_out = out, s->avail_out = sizeof out;
	r = deflate(s, 4);
	printf("deflate %d, %lu -> %lu bytes\n", r, s->total_in, s->total_out);
	r = end(s);
	printf("deflateEnd %d, frees %d of %d, bytes > 0: %d\n", r, c->frees, c->allocs, c->bytes > 0);

	// zlib's own allocator, which deflateInit_ puts in the z_stream when
	// it has none, called by the program.
	z_stream *d = calloc(1, sizeof *d);
	r = init(d, 1, version(), sizeof *d);
	int *p = d->zalloc(d->opaque, 4, sizeof(int));
	p[3] = 42;
	printf("deflateInit %d, zlib's allocator: %d\n", r, p[3]);
	d->zfree(d->opaque, p);
	printf("deflateEnd %d\n", end(d));

	create_fn create = (create_fn)dlsym(libc, "pthread_create");
	join_fn join = (join_fn)dlsym(libc, "pthread_join");
	long *ns = malloc(4 * sizeof *ns);
	unsigned long *ts = malloc(4 * sizeof *ts);
	for (int i = 0; i < 4; i++) {
		ns[i] = 100 * (i + 1);
		if (create(&ts[i], NULL, worker, &ns[i]) != 0)
			printf("pthread_create failed\n");
	}
	for (int i = 0; i < 4; i++) {
		void *r;
		join(ts[i], &r);
		printf("thread %d: %ld\n", i, *(long *)r);
		free(r);
	}

	unsigned long t;
	for (int i = 0; i < 1; i++) {
		long *v = malloc(100 * sizeof *v);
		v[0] = 1000, v[99] = 234;
		create(&t, NULL, kept, v);
	}
	long sum = 0;
	for (int i = 0; i < 2000; i++) {
		long *junk = malloc(100000 * sizeof *junk);
		junk[i % 100000] = i;
		sum += junk[i % 100000];
	}
	go = 1;
	void *kr;
	join(t, &kr);
	printf("kept: %ld (%ld)\n", *(long *)kr, sum);
	return 0;
}
