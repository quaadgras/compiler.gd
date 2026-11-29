// C's descriptors are the system's (internal/c23/fdnative_linux.go):
// those that native code opens (here libc's pipe, as libX11 opens the X
// server's connection) are polled and selected by C, those that C opens
// are read and written by native code, and C's numbers are a C
// program's (the first open is 3).
#include <dlfcn.h>
#include <fcntl.h>
#include <poll.h>
#include <stdio.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/select.h>
#include <unistd.h>

typedef int (*pipe_fn)(int *);
typedef long (*write_fn)(int, const void *, unsigned long);
typedef long (*read_fn)(int, void *, unsigned long);
typedef int (*open_fn)(const char *, int, ...);

int main(void) {
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc)
		libc = dlopen("libc.so", RTLD_NOW);
	pipe_fn npipe = (pipe_fn)dlsym(libc, "pipe");
	write_fn nwrite = (write_fn)dlsym(libc, "write");
	read_fn nread = (read_fn)dlsym(libc, "read");
	int first = open("/dev/null", O_RDONLY);
	printf("first open: %d\n", first);
	close(first);
	int p[2];
	if (npipe(p) != 0) {
		printf("pipe failed\n");
		return 1;
	}
	int mine = open("/dev/null", O_RDONLY);
	printf("distinct: %d\n", mine != p[0] && mine != p[1] && mine >= 0);

	int n;
	struct pollfd pf = {p[0], POLLIN, 0};
	printf("poll, empty: %d\n", poll(&pf, 1, 20));
	nwrite(p[1], "hello", 5);
	n = poll(&pf, 1, 1000);
	printf("poll, written: %d, POLLIN: %d\n", n, (pf.revents & POLLIN) != 0);

	fd_set rd;
	FD_ZERO(&rd);
	FD_SET(p[0], &rd);
	struct timeval tv = {1, 0};
	n = select(p[0] + 1, &rd, NULL, NULL, &tv);
	printf("select: %d, set: %d\n", n, FD_ISSET(p[0], &rd) != 0);

	// Mixed with one of the program's: a pipe of its own, empty.
	int q[2];
	pipe(q);
	struct pollfd both[2] = {{q[0], POLLIN, 0}, {p[0], POLLIN, 0}};
	n = poll(both, 2, 1000);
	printf("poll, both: %d, mine %d, native %d\n", n, both[0].revents != 0, both[1].revents != 0);

	close(mine);

	// The other way: C's descriptors, which native code reads and writes.
	nwrite(q[1], "native", 6);
	char got[8] = {0};
	long k = read(q[0], got, 6);
	printf("native wrote to C's pipe: %ld %s\n", k, got);
	int z = open("/proc/self/exe", O_RDONLY);
	char elf[4] = {0};
	k = nread(z, elf, 4);
	printf("native read C's file: %ld %c%c%c\n", k, elf[1], elf[2], elf[3]);
	close(z);

	// A file that native code opened (as Wayland gives a keymap),
	// mapped and closed by C.
	open_fn nopen = (open_fn)dlsym(libc, "open");
	int nz = nopen("/proc/self/exe", O_RDONLY);
	char *m = mmap(NULL, 4096, PROT_READ, MAP_PRIVATE, nz, 0);
	printf("mmap of native's: %d %c%c%c\n", m != MAP_FAILED, m[1], m[2], m[3]);
	munmap(m, 4096);
	int c = close(nz);
	printf("close of native's: %d, again: %d\n", c, close(nz));
	return 0;
}
