struct Vec { float x, y, z; };
float sum(const Vec *v);
const Vec *keep(const Vec *v);
const Vec *pass(const Vec *v);
extern const Vec *kept;
