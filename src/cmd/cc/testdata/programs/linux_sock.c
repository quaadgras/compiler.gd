#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <fcntl.h>
#include <errno.h>
#include <poll.h>
#include <pthread.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
static struct sockaddr_un addr;
static int send_fds(int s, const char *t, int *fds, int n) {
	struct iovec v[2] = {{(void *)t, 2}, {(void *)(t + 2), strlen(t) - 2}};
	char c[CMSG_SPACE(sizeof(int) * 4)]; memset(c, 0, sizeof c);
	struct msghdr m = {0}; m.msg_iov = v; m.msg_iovlen = 2;
	if (n) { m.msg_control = c; m.msg_controllen = CMSG_SPACE(sizeof(int) * n); struct cmsghdr *h = CMSG_FIRSTHDR(&m); h->cmsg_level = SOL_SOCKET; h->cmsg_type = SCM_RIGHTS; h->cmsg_len = CMSG_LEN(sizeof(int) * n); memcpy(CMSG_DATA(h), fds, sizeof(int) * n); }
	return sendmsg(s, &m, MSG_NOSIGNAL);
}
static void *client(void *a) {
	int s = socket(AF_UNIX, SOCK_STREAM, 0);
	if (connect(s, (struct sockaddr *)&addr, sizeof addr)) perror("connect");
	int sh = shm_open("/cc-sock-test", O_RDWR | O_CREAT | O_EXCL, 0600); shm_unlink("/cc-sock-test"); ftruncate(sh, 4096);
	char *p = mmap(0, 4096, PROT_READ | PROT_WRITE, MAP_SHARED, sh, 0); strcpy(p, "shared memory");
	int pp[2]; pipe(pp); write(pp[1], "through a pipe", 14);
	int fds[2] = {sh, pp[0]};
	send_fds(s, "hello fds", fds, 2); close(pp[0]); close(sh);
	char b[64]; int n = recv(s, b, sizeof b, 0); b[n < 0 ? 0 : n] = 0; printf("client got %s\n", b);
	printf("map %s\n", p);
	close(pp[1]); shutdown(s, SHUT_WR); n = read(s, b, sizeof b); printf("end %d\n", n); close(s);
	return 0;
}
int main(void) {
	char dir[] = "/tmp/cc-sockXXXXXX"; mkdtemp(dir); addr.sun_family = AF_UNIX; snprintf(addr.sun_path, sizeof addr.sun_path, "%s/s", dir);
	int l = socket(AF_UNIX, SOCK_STREAM, 0); int rb = bind(l, (struct sockaddr *)&addr, sizeof addr), rl = listen(l, 1); printf("bind %d listen %d\n", rb, rl);
	pthread_t t; pthread_create(&t, 0, client, 0);
	struct pollfd pf = {l, POLLIN, 0}; int rp = poll(&pf, 1, 2000); printf("poll %d\n", rp);
	int c = accept(l, 0, 0); printf("accept %d\n", c >= 3);
	char buf[64]; char ctl[CMSG_SPACE(sizeof(int) * 4)]; struct iovec v = {buf, 5}; struct msghdr m = {0}; m.msg_iov = &v; m.msg_iovlen = 1;
	int n = recvmsg(c, &m, MSG_PEEK); printf("peek %d %.5s\n", n, buf);
	m.msg_control = ctl; m.msg_controllen = sizeof ctl; v.iov_len = sizeof buf; n = recvmsg(c, &m, 0); printf("%d %.*s\n", n, n, buf);
	for (struct cmsghdr *h = CMSG_FIRSTHDR(&m); h; h = CMSG_NXTHDR(&m, h)) if (h->cmsg_type == SCM_RIGHTS) {
		int fds[2]; memcpy(fds, CMSG_DATA(h), sizeof fds); printf("fds %d\n", (int)((h->cmsg_len - sizeof *h) / sizeof(int)));
		struct stat st; fstat(fds[0], &st); printf("size %d\n", (int)st.st_size);
		char *p = mmap(0, 4096, PROT_READ | PROT_WRITE, MAP_SHARED, fds[0], 0); printf("%s\n", p); strcpy(p, "written by the server"); munmap(p, 4096); close(fds[0]);
		n = read(fds[1], buf, sizeof buf); printf("%.*s\n", n, buf); close(fds[1]);
	}
	int fl = fcntl(c, F_GETFL); fcntl(c, F_SETFL, fl | O_NONBLOCK); n = recv(c, buf, 8, 0); printf("again %d %d\n", n, n < 0 && errno == EAGAIN); fcntl(c, F_SETFL, fl);
	int ty; socklen_t tl = sizeof ty; getsockopt(c, SOL_SOCKET, SO_TYPE, &ty, &tl); printf("type %d\n", ty == SOCK_STREAM);
	send(c, "answer", 6, MSG_NOSIGNAL); n = recv(c, buf, sizeof buf, 0); printf("eof %d\n", n); int d = dup(c); close(c); write(d, "", 0); close(d);
	pthread_join(t, 0); close(l); unlink(addr.sun_path); rmdir(dir); return 0;
}
