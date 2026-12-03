#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <stddef.h>
static volatile int vn; /* defeats constant folding */
static void *volatile vg;
static void *launder(void *p) { vg = p; return vg; }
static void unsafe(const char *what) { printf("UNSAFE: %s\n", what); exit(0); }
static void ok(void) { printf("OK\n"); exit(0); }
char victim[16] = "safe";

#include <unistd.h>
#include <fcntl.h>
int main(void){ int fd = open("/proc/self/mem", O_RDWR); if (fd < 0) ok(); char x = 88; if (pwrite(fd, &x, 1, (off_t)(uintptr_t)victim) == 1 && victim[0] == 88) unsafe("/proc/self/mem wrote the program's memory"); ok(); }
