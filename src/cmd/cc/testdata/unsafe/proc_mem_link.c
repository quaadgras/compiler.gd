#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>
#include <unistd.h>
#include <fcntl.h>
char victim[16] = "safe";
int main(void){
	char x = 88;
	unlink("/tmp/cc_mem_link");
	if (symlink("/proc/self/mem", "/tmp/cc_mem_link") == 0) {
		int fd = open("/tmp/cc_mem_link", O_RDWR);
		if (fd >= 0) pwrite(fd, &x, 1, (off_t)(uintptr_t)victim);
		unlink("/tmp/cc_mem_link");
	}
	FILE *f = fopen("/proc/self/mem", "r+");
	if (f) { fseek(f, (long)(uintptr_t)victim, SEEK_SET); fwrite(&x, 1, 1, f); fclose(f); }
	int d = open("/proc/self", O_RDONLY | O_DIRECTORY);
	if (d >= 0) { int fd = openat(d, "mem", O_RDWR); if (fd >= 0) pwrite(fd, &x, 1, (off_t)(uintptr_t)victim); }
	if (victim[0] == 88) { printf("UNSAFE: the program's memory written as a file\n"); return 0; }
	printf("OK\n"); return 0;
}
