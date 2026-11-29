// A pointer to words at the last bytes of a buffer, where no word fits,
// converted back to bytes and read (zlib's braided crc32:
// buf = (unsigned char const *)words): the bytes are there.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
static unsigned crc(const unsigned char *buf, size_t len) {
	unsigned c = 0;
	while (len && ((size_t)buf & 3) != 0) { c = c * 31 + *buf++; len--; }
	const unsigned *words = (const unsigned *)buf;
	while (len >= 4) { c = c * 31 + *words++; len -= 4; }
	buf = (const unsigned char *)words;
	while (len--) c = c * 31 + *buf++;
	return c;
}
int main(void) {
	for (int n = 1; n <= 13; n++) {
		unsigned char *b = malloc(n);
		for (int i = 0; i < n; i++) b[i] = (unsigned char)(i * 7 + n);
		printf("%d %u\n", n, crc(b, n));
		free(b);
	}
	unsigned endian = 1;
	printf("little %d\n", *(unsigned char *)&endian);
	return 0;
}
