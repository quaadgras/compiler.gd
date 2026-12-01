#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <fcntl.h>
#include <errno.h>
#include <poll.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <sys/ioctl.h>
#include <sys/inotify.h>
#include <sys/syscall.h>
int main(void) {
	char dir[] = "/tmp/cc-inoXXXXXX";
	mkdtemp(dir);
	int in = inotify_init1(IN_NONBLOCK | IN_CLOEXEC);
	int wd = inotify_add_watch(in, dir, IN_CREATE | IN_DELETE);
	printf("%d %d\n", in >= 3, wd);
	char buf[4096];
	int r0 = read(in, buf, sizeof buf); printf("%d %d\n", r0, errno == EAGAIN);
	char p[64]; snprintf(p, sizeof p, "%s/f", dir);
	int fd = open(p, O_CREAT | O_RDWR, 0600); close(fd);
	struct pollfd pf = {in, POLLIN, 0};
	int pr = poll(&pf, 1, 1000); printf("poll %d %d\n", pr, pf.revents);
	int n = read(in, buf, sizeof buf);
	struct inotify_event *e = (struct inotify_event *)buf;
	printf("%d %s %d\n", n == sizeof *e + e->len, e->name, e->mask == IN_CREATE);
	printf("fl %d\n", (fcntl(in, F_GETFL) & O_NONBLOCK) != 0);
	unlink(p); rmdir(dir); inotify_rm_watch(in, wd); printf("close %d\n", close(in));
	int s = shm_open("/cc-dev-test", O_RDWR | O_CREAT | O_EXCL, 0600); shm_unlink("/cc-dev-test");
	ftruncate(s, 8192);
	unsigned char *m = mmap(0, 8192, PROT_READ | PROT_WRITE, MAP_SHARED, s, 0);
	memset(m, 7, 8192); m[5000] = 42;
	unsigned char b[4]; pread(s, b, 2, 4999); printf("shm %d %d\n", b[0], b[1]);
	unsigned *w = (unsigned *)m; w[3] = 0x01020304; pread(s, b, 4, 12); printf("%d %d\n", b[0], b[3]);
	pwrite(s, "zz", 2, 100); printf("%c\n", m[101]); munmap(m, 8192); close(s);
	struct stat st; int z = open("/dev/null", O_RDWR); printf("%d\n", fstat(z, &st) == 0 && S_ISCHR(st.st_mode)); close(z);
	printf("%d %d\n", syscall(SYS_getpid) == getpid(), syscall(SYS_gettid) > 0);
	return 0;
}
