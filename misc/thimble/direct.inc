// A method of the engine's, called with its arguments in registers (the
// compiler's gdDirectCall, graphics.gd's directN): thimble_direct, which is
// what the program calls, keeps the registers and calls thimble_direct_c,
// which packs the arguments as the engine's call by pointers has them, and
// has the result back in registers.
//
// Before this is included: THIMBLE_PTRCALL(method, object, points, result).

struct thimble_direct {
	uint64_t x[16]; // method, object, shape, signature, then the arguments' integers
	uint64_t d[8];  // the arguments' floating-point numbers
};

void thimble_direct(void);

// A number of the signature: three bits, from the lowest. The first four
// are the result's.
static const uint8_t thimble_direct_sizes[8] = { 0, 1, 2, 4, 8, 4, 8, 0 };

static const uint8_t thimble_shape_sizes[16] = { 0, 1, 2, 4, 8, 8, 12, 16, 16, 24, 24, 36, 48, 64, 0, 0 };
static const uint8_t thimble_shape_aligns[16] = { 1, 1, 2, 4, 8, 4, 4, 8, 4, 8, 4, 4, 4, 4, 1, 1 };

void thimble_direct_c(struct thimble_direct *s) {
	uint64_t method = s->x[0], object = s->x[1], shape = s->x[2], signature = s->x[3];
	uint64_t results = signature & 0xFFF;
	signature >>= 12;
	uint8_t packed[256] __attribute__((aligned(8)));
	uint64_t result[8] = { 0 };
	const void *points[17];
	int count = 0, ints = 4, floats = 0;
	size_t offset = 0;
	for (uint64_t rest = shape >> 4; rest && count < 16; rest >>= 4) {
		unsigned code = rest & 0xF;
		if (!code) break;
		size_t align = thimble_shape_aligns[code];
		offset = (offset + (align - 1)) & ~(align - 1);
		points[count++] = packed + offset;
		size_t end = offset + thimble_shape_sizes[code];
		if (end > sizeof packed) abort();
		for (size_t at = offset; at < end;) {
			unsigned kind = signature & 7;
			size_t size = thimble_direct_sizes[kind];
			if (!size) abort(); // (the shape and the signature are of different calls)
			signature >>= 3;
			at = (at + (size - 1)) & ~(size - 1);
			memcpy(packed + at, kind >= 5 ? &s->d[floats++] : &s->x[ints++], size);
			at += size;
		}
		offset = end;
	}
	points[count] = NULL;
	THIMBLE_PTRCALL(method, object, points, result);
	ints = floats = 0;
	for (size_t at = 0; results;) {
		unsigned kind = results & 7;
		size_t size = thimble_direct_sizes[kind];
		results >>= 3;
		at = (at + (size - 1)) & ~(size - 1);
		uint64_t *to = kind >= 5 ? &s->d[floats++] : &s->x[ints++];
		*to = 0;
		memcpy(to, (uint8_t *)result + at, size);
		at += size;
	}
}
