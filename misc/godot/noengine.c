// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// The functions of the engine's that the standard library calls (package
// syscall's engine_godot.go: its files and its network are the engine's),
// for a program that is run with no engine (run.sh): there is no ClassDB,
// which is how the library knows, and it then calls none of the others.

#include <stdbool.h>
#include <stdint.h>

#define V uint64_t v0, uint64_t v1, uint64_t v2

uintptr_t gd_string_intern(uint32_t encoding, const char *text, int64_t len) { return 0; }
uintptr_t gd_string_decode(uint32_t encoding, const char *text, int64_t len) { return 0; }
int64_t gd_string_encode(uint32_t encoding, uintptr_t s, char *buf, int64_t cap) { return 0; }
void gd_builtin_free(uint32_t type, void *value) {}
void gd_variant_from(uint32_t type, const void *value, void *result) {}
void gd_variant_into(uint32_t type, V, void *result) {}
uint32_t gd_variant_type(V) { return 0; }
void gd_variant_free(V) {}
uintptr_t gd_variant_data(uint32_t type, V) { return 0; }
void gd_variant_call(V, uintptr_t method, int64_t count, const void *args, void *result, void *err) {}
bool gd_variant_get_indexed(V, int64_t index, void *result, bool *out_of_bounds) { return false; }
void gd_type_construct(uint32_t type, int64_t count, const void *args, void *result, void *err) {}
uintptr_t gd_packed_array_data(uint32_t type, uintptr_t a0, uintptr_t a1, int64_t index) { return 0; }
uintptr_t gd_packed_array_edit(uint32_t type, void *array, int64_t index) { return 0; }
uintptr_t gd_object_singleton(uintptr_t name) { return 0; }
int64_t gd_file_access_read(uintptr_t file, char *buf, int64_t cap) { return 0; }
void gd_file_access_write(uintptr_t file, const char *buf, int64_t len) {}
