#include "v.h"
const Vec *kept;
float sum(const Vec *v) { return v->x + v->y + v->z; }
const Vec *keep(const Vec *v) { kept = v; return v; }
const Vec *pass(const Vec *v) { return v; }
