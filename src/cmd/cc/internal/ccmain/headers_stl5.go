// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ccmain

import (
	"fmt"
	"slices"
	"strings"
)

// edit replaces old, which the header name has once, with new.
func editHeader(name, old, new string) {
	h := sysHeaders[name]
	if strings.Count(h, old) != 1 {
		panic(fmt.Sprintf("cc: <%s> has %q %d times", name, old, strings.Count(h, old)))
	}
	sysHeaders[name] = strings.Replace(h, old, new, 1)
}

// What more of C++'s library Godot's thirdparty code uses: tuples and
// variants, the containers with equal keys, scans, the functors of the
// operators, the functions of atomics and random numbers.
func init() {
	var ops strings.Builder
	for _, o := range []struct{ name, op, ret string }{
		{"plus", "+", "T"}, {"minus", "-", "T"}, {"multiplies", "*", "T"}, {"divides", "/", "T"}, {"modulus", "%", "T"},
		{"bit_and", "&", "T"}, {"bit_or", "|", "T"}, {"bit_xor", "^", "T"},
		{"less", "<", "bool"}, {"greater", ">", "bool"}, {"less_equal", "<=", "bool"}, {"greater_equal", ">=", "bool"},
		{"equal_to", "==", "bool"}, {"not_equal_to", "!=", "bool"}, {"logical_and", "&&", "bool"}, {"logical_or", "||", "bool"},
	} {
		fmt.Fprintf(&ops, "template <class T = void> struct %s { constexpr %s operator()(const T &a, const T &b) const { return a %s b; } };\n", o.name, o.ret, o.op)
		fmt.Fprintf(&ops, "template <> struct %s<void> {\n\ttemplate <class A, class B> constexpr auto operator()(const A &a, const B &b) const { return a %s b; }\n};\n", o.name, o.op)
	}
	ops.WriteString(`template <class T = void> struct negate { constexpr T operator()(const T &a) const { return -a; } };
template <class T = void> struct logical_not { constexpr bool operator()(const T &a) const { return !a; } };
`)
	for _, o := range []struct{ name, op string }{{"less", "<"}, {"greater", ">"}, {"equal_to", "=="}} {
		editHeader("functional", fmt.Sprintf("template <class T = void> struct %s { constexpr bool operator()(const T &a, const T &b) const { return a %s b; } };\n", o.name, o.op), "")
	}
	sysHeaders["__ops"] = "#ifndef __CC_OPS\n#define __CC_OPS\nnamespace std {\n" + ops.String() + "}\n#endif\n"
	editHeader("functional", "#include <type_traits>\n", "#include <type_traits>\n#include <__ops>\n")

	editHeader("numeric", "#define __CC_NUMERIC\n", "#define __CC_NUMERIC\n#include <__ops>\n#include <iterator>\n")
	editHeader("numeric", "template <class I, class T> void iota(", `template <class I, class O, class F, class T> O inclusive_scan(I first, I last, O out, F f, T sum) {
	for (; first != last; ++first, ++out) {
		sum = f(sum, *first);
		*out = sum;
	}
	return out;
}
template <class I, class O, class F> O inclusive_scan(I first, I last, O out, F f) {
	if (first == last)
		return out;
	typename iterator_traits<I>::value_type sum = *first;
	*out = sum;
	++first;
	++out;
	return std::inclusive_scan(first, last, out, f, sum);
}
template <class I, class O> O inclusive_scan(I first, I last, O out) { return std::inclusive_scan(first, last, out, plus<>()); }
template <class I, class O> O partial_sum(I first, I last, O out) { return std::inclusive_scan(first, last, out, plus<>()); }
template <class I, class O, class F> O partial_sum(I first, I last, O out, F f) { return std::inclusive_scan(first, last, out, f); }
// (The element is read before its place is written: the ranges may be
// the same.)
template <class I, class O, class T, class F> O exclusive_scan(I first, I last, O out, T sum, F f) {
	for (; first != last; ++first, ++out) {
		T next = f(sum, *first);
		*out = sum;
		sum = next;
	}
	return out;
}
template <class I, class O, class T> O exclusive_scan(I first, I last, O out, T sum) { return std::exclusive_scan(first, last, out, sum, plus<>()); }
template <class I, class T, class F> T reduce(I first, I last, T sum, F f) { return std::accumulate(first, last, sum, f); }
template <class I, class T> T reduce(I first, I last, T sum) { return std::accumulate(first, last, sum); }
template <class I> typename iterator_traits<I>::value_type reduce(I first, I last) { return std::accumulate(first, last, typename iterator_traits<I>::value_type()); }
template <class I, class J, class T> T inner_product(I first, I last, J b, T sum) {
	for (; first != last; ++first, ++b)
		sum = sum + *first * *b;
	return sum;
}
template <class T> constexpr T gcd(T a, T b) {
	while (b != 0) {
		T t = a % b;
		a = b;
		b = t;
	}
	return a < 0 ? -a : a;
}
template <class I, class T> void iota(`)

	var at strings.Builder
	at.WriteString("template <class T> struct __atomic_arg { typedef T type; };\n")
	at.WriteString("template <class T> T atomic_load(const atomic<T> *p) noexcept { return p->load(); }\n")
	at.WriteString("template <class T> T atomic_load_explicit(const atomic<T> *p, memory_order o) noexcept { return p->load(o); }\n")
	at.WriteString("template <class T> void atomic_store(atomic<T> *p, typename __atomic_arg<T>::type v) noexcept { p->store(v); }\n")
	at.WriteString("template <class T> void atomic_store_explicit(atomic<T> *p, typename __atomic_arg<T>::type v, memory_order o) noexcept { p->store(v, o); }\n")
	for _, f := range []string{"exchange", "fetch_add", "fetch_sub", "fetch_and", "fetch_or", "fetch_xor"} {
		fmt.Fprintf(&at, "template <class T> T atomic_%s(atomic<T> *p, typename __atomic_arg<T>::type v) noexcept { return p->%[1]s(v); }\n", f)
		fmt.Fprintf(&at, "template <class T> T atomic_%s_explicit(atomic<T> *p, typename __atomic_arg<T>::type v, memory_order o) noexcept { return p->%[1]s(v, o); }\n", f)
	}
	for _, f := range []string{"strong", "weak"} {
		fmt.Fprintf(&at, "template <class T> bool atomic_compare_exchange_%s(atomic<T> *p, T *e, typename __atomic_arg<T>::type d) noexcept { return p->compare_exchange_%[1]s(*e, d); }\n", f)
	}
	a := sysHeaders["atomic"]
	i := strings.LastIndex(a, "}\n#define ATOMIC_FLAG_INIT")
	sysHeaders["atomic"] = a[:i] + at.String() + a[i:]

	// The containers with equal keys: an iterator of one is one of the
	// other kind's, as they have the same table.
	s := sysHeaders["set"]
	s = strings.Replace(s, "#include <functional>\n", "#include <functional>\n#include <iterator>\n", 1)
	b, e := strings.Index(s, "template <class K, class L, bool Multi>"), strings.Index(s, "template <class K, class L = less<K>, class A = allocator<K>> using set")
	end := strings.LastIndex(s, "}\n#endif")
	set := s[b:e]
	set = strings.Replace(set, "template <class K, class L, bool Multi>", "template <class K, class L = less<K>, class A = allocator<K>>", 1)
	ib := strings.Index(set, "	pair<iterator, bool> insert(const K &k) {")
	ie := strings.Index(set, "	using __base::erase;")
	common := `	template <class I> void insert(I first, I last) {
		for (; first != last; ++first)
			insert(*first);
	}
	void insert(initializer_list<K> l) {
		for (const K *p = l.begin(); p != l.end(); ++p)
			insert(*p);
	}
	pair<iterator, iterator> equal_range(const K &k) const { return pair<iterator, iterator>(lower_bound(k), upper_bound(k)); }
	iterator erase(const_iterator first, const_iterator last) {
		while (first != last)
			first = erase(first);
		return last;
	}
`
	unique := `	pair<iterator, bool> insert(const K &k) {
		__node *n = this->__find(k);
		if (n)
			return pair<iterator, bool>(iterator(n, this), false);
		n = this->__alloc();
		new ((void *)&n->__v) K(k);
		this->__put(this->__upper(k), n);
		return pair<iterator, bool>(iterator(n, this), true);
	}
	iterator insert(const_iterator, const K &k) { return insert(k).first; }
	template <class... Args> pair<iterator, bool> emplace(Args &&...args) { return insert(K(static_cast<Args &&>(args)...)); }
`
	multi := `	iterator insert(const K &k) {
		__node *n = this->__alloc();
		new ((void *)&n->__v) K(k);
		this->__put(this->__upper(k), n);
		return iterator(n, this);
	}
	iterator insert(const_iterator, const K &k) { return insert(k); }
	template <class... Args> iterator emplace(Args &&...args) { return insert(K(static_cast<Args &&>(args)...)); }
`
	sysHeaders["set"] = s[:b] +
		strings.ReplaceAll(set[:ib]+unique+common+set[ie:], "__set", "set") +
		strings.ReplaceAll(set[:ib]+multi+common+set[ie:], "__set", "multiset") + s[end:]

	m := sysHeaders["map"]
	b, end = strings.Index(m, "template <class K, class T, class L"), strings.LastIndex(m, "}\n#endif")
	mm := strings.ReplaceAll(m[b:end], "class map :", "class multimap :")
	for _, r := range []string{"map()", "map(const map &o)", "map(map &&o)", "map(initializer", "map &operator=(const map &o)", "map &operator=(map &&o)"} {
		mm = strings.ReplaceAll(mm, "\t"+r, "\tmulti"+strings.ReplaceAll(strings.ReplaceAll(r, "const map", "const multimap"), "(map", "(multimap"))
	}
	ib = strings.Index(mm, "	T &operator[]")
	ie = strings.Index(mm, "	using __base::erase;")
	ranges := `	pair<iterator, iterator> equal_range(const K &k) { return pair<iterator, iterator>(lower_bound(k), upper_bound(k)); }
	pair<const_iterator, const_iterator> equal_range(const K &k) const { return pair<const_iterator, const_iterator>(lower_bound(k), upper_bound(k)); }
	iterator erase(const_iterator first, const_iterator last) {
		while (first != last)
			first = erase(first);
		return iterator(last.__p, this);
	}
`
	mm = mm[:ib] + `	iterator insert(const value_type &v) {
		__node *n = this->__alloc();
		new ((void *)&n->__v) value_type(v);
		this->__put(this->__upper(v.first), n);
		return iterator(n, this);
	}
	template <class I> void insert(I first, I last) {
		for (; first != last; ++first)
			insert(*first);
	}
	template <class... Args> iterator emplace(Args &&...args) {
		__node *n = this->__alloc();
		new ((void *)&n->__v) value_type(static_cast<Args &&>(args)...);
		this->__put(this->__upper(n->__v.first), n);
		return iterator(n, this);
	}
` + ranges + mm[ie:]
	m = strings.Replace(m, "	using __base::erase;", ranges+"	using __base::erase;", 1)
	end = strings.LastIndex(m, "}\n#endif")
	sysHeaders["map"] = m[:end] + mm + m[end:]
	editHeader("map", "#include <functional>\n", "#include <functional>\n#include <iterator>\n")

	// The element a tuple of N has first is the last base's: get<I> is
	// the member of the base that has N-I elements.
	sysHeaders["tuple"] = `#ifndef __CC_TUPLE
#define __CC_TUPLE
#include <stddef.h>
#include <type_traits>
#include <utility>
namespace std {
template <class... T> class tuple;
template <size_t I, class T> struct __tuple_at;
template <class T> struct tuple_size;
template <class... T> struct tuple_size<tuple<T...>> : integral_constant<size_t, sizeof...(T)> {};
template <class A, class B> struct tuple_size<pair<A, B>> : integral_constant<size_t, 2> {};
template <class T> struct tuple_size<const T> : tuple_size<T> {};
template <class T> inline constexpr size_t tuple_size_v = tuple_size<T>::value;
template <> class tuple<> {
public:
	constexpr tuple() noexcept {}
};
// (The last is no base of its own: it has no empty one.)
template <class H>
class tuple<H> {
public:
	H __h;
	constexpr tuple() : __h() {}
	constexpr tuple(const H &h) : __h(h) {}
	tuple(const tuple &) = default;
	template <class UH, class = enable_if_t<!is_same_v<tuple<UH>, tuple>>>
	constexpr tuple(const tuple<UH> &o) : __h(o.__h) {}
	tuple &operator=(const tuple &o) {
		__h = o.__h;
		return *this;
	}
	template <class UH, class = enable_if_t<!is_same_v<tuple<UH>, tuple>>>
	tuple &operator=(const tuple<UH> &o) {
		__h = o.__h;
		return *this;
	}
};
template <class H, class... R>
class tuple<H, R...> : public tuple<R...> {
public:
	H __h;
	constexpr tuple() : tuple<R...>(), __h() {}
	constexpr tuple(const H &h, const R &...r) : tuple<R...>(r...), __h(h) {}
	tuple(const tuple &) = default;
	template <class UH, class... UR, class = enable_if_t<sizeof...(UR) == sizeof...(R) && !is_same_v<tuple<UH, UR...>, tuple>>>
	constexpr tuple(const tuple<UH, UR...> &o) : tuple<R...>(static_cast<const tuple<UR...> &>(o)), __h(o.__h) {}
	tuple &operator=(const tuple &o) {
		static_cast<tuple<R...> &>(*this) = static_cast<const tuple<R...> &>(o);
		__h = o.__h;
		return *this;
	}
	template <class UH, class... UR, class = enable_if_t<sizeof...(UR) == sizeof...(R) && !is_same_v<tuple<UH, UR...>, tuple>>>
	tuple &operator=(const tuple<UH, UR...> &o) {
		static_cast<tuple<R...> &>(*this) = static_cast<const tuple<UR...> &>(o);
		__h = o.__h;
		return *this;
	}
	template <class A, class B>
	tuple &operator=(const pair<A, B> &o) {
		__h = o.first;
		static_cast<tuple<R...> &>(*this).__h = o.second;
		return *this;
	}
};
template <class H, class... R> struct __tuple_at<0, tuple<H, R...>> {
	typedef H type;
	typedef tuple<H, R...> __base;
};
template <size_t I, class H, class... R> struct __tuple_at<I, tuple<H, R...>> : __tuple_at<I - 1, tuple<R...>> {};
template <size_t I, class T> struct tuple_element;
template <size_t I, class... T> struct tuple_element<I, tuple<T...>> { typedef typename __tuple_at<I, tuple<T...>>::type type; };
template <class A, class B> struct tuple_element<0, pair<A, B>> { typedef A type; };
template <class A, class B> struct tuple_element<1, pair<A, B>> { typedef B type; };
template <size_t I, class T> using tuple_element_t = typename tuple_element<I, T>::type;
template <size_t I, class... T> constexpr typename __tuple_at<I, tuple<T...>>::type &get(tuple<T...> &t) noexcept { return static_cast<typename __tuple_at<I, tuple<T...>>::__base &>(t).__h; }
template <size_t I, class... T> constexpr const typename __tuple_at<I, tuple<T...>>::type &get(const tuple<T...> &t) noexcept { return static_cast<const typename __tuple_at<I, tuple<T...>>::__base &>(t).__h; }
template <size_t I, class... T> constexpr typename __tuple_at<I, tuple<T...>>::type &&get(tuple<T...> &&t) noexcept { return static_cast<typename __tuple_at<I, tuple<T...>>::type &&>(static_cast<typename __tuple_at<I, tuple<T...>>::__base &>(t).__h); }
template <class... T> constexpr tuple<decay_t<T>...> make_tuple(T &&...a) { return tuple<decay_t<T>...>(static_cast<T &&>(a)...); }
template <class... T> constexpr tuple<T &...> tie(T &...a) noexcept { return tuple<T &...>(a...); }
inline constexpr bool operator==(const tuple<> &, const tuple<> &) { return true; }
inline constexpr bool operator<(const tuple<> &, const tuple<> &) { return false; }
template <class H, class UH> constexpr bool operator==(const tuple<H> &a, const tuple<UH> &b) { return a.__h == b.__h; }
template <class H, class UH> constexpr bool operator<(const tuple<H> &a, const tuple<UH> &b) { return a.__h < b.__h; }
template <class H, class H2, class... R, class UH, class UH2, class... UR> constexpr bool operator==(const tuple<H, H2, R...> &a, const tuple<UH, UH2, UR...> &b) { return a.__h == b.__h && static_cast<const tuple<H2, R...> &>(a) == static_cast<const tuple<UH2, UR...> &>(b); }
template <class... T, class... U> constexpr bool operator!=(const tuple<T...> &a, const tuple<U...> &b) { return !(a == b); }
template <class H, class H2, class... R, class UH, class UH2, class... UR> constexpr bool operator<(const tuple<H, H2, R...> &a, const tuple<UH, UH2, UR...> &b) { return a.__h < b.__h || !(b.__h < a.__h) && static_cast<const tuple<H2, R...> &>(a) < static_cast<const tuple<UH2, UR...> &>(b); }
}
#endif
`

	// A variant has a place for each alternative: they do not share it,
	// as the memory of one that has pointers is not another's.
	sysHeaders["variant"] = `#ifndef __CC_VARIANT
#define __CC_VARIANT
#include <stddef.h>
#include <stdlib.h>
#include <new>
#include <type_traits>
#include <utility>
namespace std {
template <class... T> struct __variant_store;
template <> struct __variant_store<> {
	void __construct(size_t, const __variant_store &) {}
	void __destroy(size_t) {}
	bool __eq(size_t, const __variant_store &) const { return true; }
};
template <class H, class... R> struct __variant_store<H, R...> {
	union {
		H __h;
		char __d;
	};
	__variant_store<R...> __r;
	__variant_store() : __d(0) {}
	~__variant_store() {}
	void __construct(size_t i, const __variant_store &o) {
		if (i == 0)
			new ((void *)&__h) H(o.__h);
		else
			__r.__construct(i - 1, o.__r);
	}
	void __destroy(size_t i) {
		if (i == 0)
			__h.~H();
		else
			__r.__destroy(i - 1);
	}
	bool __eq(size_t i, const __variant_store &o) const { return i == 0 ? __h == o.__h : __r.__eq(i - 1, o.__r); }
};
template <class X, class... T> struct __variant_index;
template <class X, class... R> struct __variant_index<X, X, R...> {
	static constexpr size_t value = 0;
	template <class S> static X &__get(S &s) { return s.__h; }
	template <class S> static const X &__cget(const S &s) { return s.__h; }
};
template <class X, class H, class... R> struct __variant_index<X, H, R...> {
	static constexpr size_t value = 1 + __variant_index<X, R...>::value;
	template <class S> static X &__get(S &s) { return __variant_index<X, R...>::__get(s.__r); }
	template <class S> static const X &__cget(const S &s) { return __variant_index<X, R...>::__cget(s.__r); }
};
template <size_t I, class... T> struct __variant_nth;
template <class H, class... R> struct __variant_nth<0, H, R...> { typedef H type; };
template <size_t I, class H, class... R> struct __variant_nth<I, H, R...> { typedef typename __variant_nth<I - 1, R...>::type type; };
inline constexpr size_t variant_npos = (size_t)-1;
struct monostate {};
inline constexpr bool operator==(monostate, monostate) { return true; }
template <class... T>
class variant {
public:
	__variant_store<T...> __s;
	size_t __i;
	variant() : __i(0) { new ((void *)&__s.__h) typename __variant_nth<0, T...>::type(); }
	variant(const variant &o) : __i(o.__i) { __s.__construct(__i, o.__s); }
	template <class X, class = enable_if_t<!is_same_v<decay_t<X>, variant>>>
	variant(const X &x) : __i(__variant_index<X, T...>::value) { new ((void *)&__variant_index<X, T...>::__get(__s)) X(x); }
	~variant() { __s.__destroy(__i); }
	variant &operator=(const variant &o) {
		if (this != &o) {
			__s.__destroy(__i);
			__i = o.__i;
			__s.__construct(__i, o.__s);
		}
		return *this;
	}
	template <class X, class = enable_if_t<!is_same_v<decay_t<X>, variant>>>
	variant &operator=(const X &x) {
		emplace<X>(x);
		return *this;
	}
	template <class X, class... A> X &emplace(A &&...a) {
		__s.__destroy(__i);
		__i = __variant_index<X, T...>::value;
		return *new ((void *)&__variant_index<X, T...>::__get(__s)) X(static_cast<A &&>(a)...);
	}
	constexpr size_t index() const noexcept { return __i; }
	constexpr bool valueless_by_exception() const noexcept { return false; }
};
template <class X, class... T> bool holds_alternative(const variant<T...> &v) noexcept { return v.__i == __variant_index<X, T...>::value; }
template <class X, class... T> X &get(variant<T...> &v) {
	if (v.__i != __variant_index<X, T...>::value)
		abort();
	return __variant_index<X, T...>::__get(v.__s);
}
template <class X, class... T> const X &get(const variant<T...> &v) {
	if (v.__i != __variant_index<X, T...>::value)
		abort();
	return __variant_index<X, T...>::__cget(v.__s);
}
template <class X, class... T> X *get_if(variant<T...> *v) noexcept { return v && v->__i == __variant_index<X, T...>::value ? &__variant_index<X, T...>::__get(v->__s) : nullptr; }
template <class X, class... T> const X *get_if(const variant<T...> *v) noexcept { return v && v->__i == __variant_index<X, T...>::value ? &__variant_index<X, T...>::__cget(v->__s) : nullptr; }
template <class... T> bool operator==(const variant<T...> &a, const variant<T...> &b) { return a.__i == b.__i && a.__s.__eq(a.__i, b.__s); }
template <class... T> bool operator!=(const variant<T...> &a, const variant<T...> &b) { return !(a == b); }
}
#endif
`

	// The engines are the standard's, and the distributions make of them
	// what libstdc++'s do.
	sysHeaders["random"] = `#ifndef __CC_RANDOM
#define __CC_RANDOM
#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>
#include <math.h>
#include <limits>
namespace std {
template <class U, size_t W, size_t N, size_t M, size_t R, U A, size_t UU, U D, size_t S, U B, size_t TT, U C, size_t L, U F>
class mersenne_twister_engine {
	U __x[N];
	size_t __p;
	static constexpr U __mask() { return ~(U)0 >> (sizeof(U) * 8 - W); }
	void __gen() {
		const U upper = (~(U)0 << R) & __mask(), lower = ~(~(U)0 << R);
		for (size_t k = 0; k < N; k++) {
			U y = (__x[k] & upper) | (__x[(k + 1) % N] & lower);
			__x[k] = __x[(k + M) % N] ^ (y >> 1) ^ ((y & 1) ? A : 0);
		}
		__p = 0;
	}

public:
	typedef U result_type;
	static constexpr U default_seed = 5489u;
	mersenne_twister_engine() { seed(5489u); }
	explicit mersenne_twister_engine(U s) { seed(s); }
	void seed(U s = 5489u) {
		__x[0] = s & __mask();
		for (size_t i = 1; i < N; i++) {
			U x = __x[i - 1];
			x ^= x >> (W - 2);
			x *= F;
			x += i;
			__x[i] = x & __mask();
		}
		__p = N;
	}
	static constexpr U min() { return 0; }
	static constexpr U max() { return ~(U)0 >> (sizeof(U) * 8 - W); }
	U operator()() {
		if (__p >= N)
			__gen();
		U z = __x[__p++];
		z ^= (z >> UU) & D;
		z ^= (z << S) & B;
		z ^= (z << TT) & C;
		z ^= z >> L;
		return z;
	}
	void discard(unsigned long long n) {
		while (n--)
			(*this)();
	}
};
typedef mersenne_twister_engine<uint_fast32_t, 32, 624, 397, 31, 0x9908b0dful, 11, 0xfffffffful, 7, 0x9d2c5680ul, 15, 0xefc60000ul, 18, 1812433253ul> mt19937;
typedef mersenne_twister_engine<uint_fast64_t, 64, 312, 156, 31, 0xb5026f5aa96619e9ull, 29, 0x5555555555555555ull, 17, 0x71d67fffeda60000ull, 37, 0xfff7eee000000000ull, 43, 6364136223846793005ull> mt19937_64;
template <class U, U A, U C, U M>
class linear_congruential_engine {
	U __x;

public:
	typedef U result_type;
	linear_congruential_engine() { seed(1u); }
	explicit linear_congruential_engine(U s) { seed(s); }
	void seed(U s = 1u) { __x = C % M == 0 && s % M == 0 ? 1 : s % M; }
	static constexpr U min() { return C == 0 ? 1 : 0; }
	static constexpr U max() { return M - 1; }
	U operator()() { return __x = (A * __x + C) % M; }
};
typedef linear_congruential_engine<uint_fast32_t, 16807ul, 0ul, 2147483647ul> minstd_rand0;
typedef linear_congruential_engine<uint_fast32_t, 48271ul, 0ul, 2147483647ul> minstd_rand;
typedef minstd_rand0 default_random_engine;
class random_device {
public:
	typedef unsigned int result_type;
	random_device() {}
	static constexpr unsigned min() { return 0; }
	static constexpr unsigned max() { return 0xffffffffu; }
	unsigned operator()() {
		unsigned v = 0;
		arc4random_buf(&v, sizeof v);
		return v;
	}
	double entropy() const noexcept { return 32; }
};
template <class R, size_t Bits, class G> R generate_canonical(G &g) {
	const size_t want = Bits < (size_t)numeric_limits<R>::digits ? Bits : (size_t)numeric_limits<R>::digits;
	const long double r = (long double)G::max() - (long double)G::min() + 1.0L;
	size_t log2r = 0;
	for (long double x = r; x >= 2; x /= 2)
		log2r++;
	size_t k = (want + log2r - 1) / log2r;
	if (k < 1)
		k = 1;
	R sum = 0, mul = 1;
	for (; k != 0; --k) {
		sum += (R)(g() - G::min()) * mul;
		mul *= r;
	}
	R v = sum / mul;
	if (v >= (R)1)
		v = (R)1 - numeric_limits<R>::epsilon() / 2;
	return v;
}
template <class R = double>
class uniform_real_distribution {
	R __a, __b;

public:
	typedef R result_type;
	explicit uniform_real_distribution(R a = 0, R b = 1) : __a(a), __b(b) {}
	void reset() {}
	R a() const { return __a; }
	R b() const { return __b; }
	template <class G> R operator()(G &g) { return generate_canonical<R, (size_t)-1>(g) * (__b - __a) + __a; }
};
template <class I = int>
class uniform_int_distribution {
	I __a, __b;

public:
	typedef I result_type;
	explicit uniform_int_distribution(I a = 0, I b = numeric_limits<I>::max()) : __a(a), __b(b) {}
	void reset() {}
	I a() const { return __a; }
	I b() const { return __b; }
	template <class G> I operator()(G &g) {
		const uint64_t grange = (uint64_t)G::max() - (uint64_t)G::min(), range = (uint64_t)__b - (uint64_t)__a;
		uint64_t ret;
		if (grange > range) {
			const uint64_t n = range + 1;
			if (grange == 0xffffffffull) {
				uint64_t product = (uint64_t)(uint32_t)(g() - G::min()) * n;
				uint32_t low = (uint32_t)product;
				if (low < n) {
					uint32_t threshold = -(uint32_t)n % (uint32_t)n;
					while (low < threshold) {
						product = (uint64_t)(uint32_t)(g() - G::min()) * n;
						low = (uint32_t)product;
					}
				}
				ret = product >> 32;
			} else if (grange == 0xffffffffffffffffull) {
				unsigned __int128 product = (unsigned __int128)(uint64_t)(g() - G::min()) * n;
				uint64_t low = (uint64_t)product;
				if (low < n) {
					uint64_t threshold = -n % n;
					while (low < threshold) {
						product = (unsigned __int128)(uint64_t)(g() - G::min()) * n;
						low = (uint64_t)product;
					}
				}
				ret = (uint64_t)(product >> 64);
			} else {
				const uint64_t scaling = grange / n, past = n * scaling;
				do
					ret = (uint64_t)g() - (uint64_t)G::min();
				while (ret >= past);
				ret /= scaling;
			}
		} else if (grange < range) {
			uint64_t tmp;
			do {
				const uint64_t n = grange + 1;
				uniform_int_distribution<uint64_t> d(0, range / n);
				tmp = n * d(g);
				ret = tmp + ((uint64_t)g() - (uint64_t)G::min());
			} while (ret > range || ret < tmp);
		} else {
			ret = (uint64_t)g() - (uint64_t)G::min();
		}
		return (I)(ret + (uint64_t)__a);
	}
};
template <class R = double>
class normal_distribution {
	R __m, __s, __saved;
	bool __has;

public:
	typedef R result_type;
	explicit normal_distribution(R m = 0, R s = 1) : __m(m), __s(s), __saved(0), __has(false) {}
	void reset() { __has = false; }
	R mean() const { return __m; }
	R stddev() const { return __s; }
	template <class G> R operator()(G &g) {
		R ret;
		if (__has) {
			__has = false;
			ret = __saved;
		} else {
			R x, y, r2;
			do {
				x = (R)2 * generate_canonical<R, (size_t)-1>(g) - (R)1;
				y = (R)2 * generate_canonical<R, (size_t)-1>(g) - (R)1;
				r2 = x * x + y * y;
			} while (r2 > (R)1 || r2 == (R)0);
			const R mult = std::sqrt((R)-2 * std::log(r2) / r2);
			__saved = x * mult;
			__has = true;
			ret = y * mult;
		}
		return ret * __s + __m;
	}
};
}
#endif
`
	editHeader("random", "#include <math.h>\n", "#include <cmath>\n")

	editHeader("string", "	constexpr const C *end() const noexcept { return __p + __n; }\n	void remove_prefix", `	constexpr const C *end() const noexcept { return __p + __n; }
	typedef std::reverse_iterator<const C *> reverse_iterator;
	typedef std::reverse_iterator<const C *> const_reverse_iterator;
	typedef C &reference;
	typedef const C &const_reference;
	typedef ptrdiff_t difference_type;
	typedef Tr traits_type;
	constexpr const C *cbegin() const noexcept { return __p; }
	constexpr const C *cend() const noexcept { return __p + __n; }
	const_reverse_iterator rbegin() const noexcept { return const_reverse_iterator(end()); }
	const_reverse_iterator rend() const noexcept { return const_reverse_iterator(begin()); }
	void remove_prefix`)

	editHeader("memory", "#define __CC_MEMORY\n", "#define __CC_MEMORY\n#include <tuple>\n")
	editHeader("map", "#include <functional>\n", "#include <functional>\n#include <tuple>\n")
	u := sysHeaders["utility"]
	i = strings.LastIndex(u, "struct in_place_t")
	sysHeaders["utility"] = u[:i] + `template <class T, T... I> struct integer_sequence {
	typedef T value_type;
	static constexpr size_t size() noexcept { return sizeof...(I); }
};
template <size_t... I> using index_sequence = integer_sequence<size_t, I...>;
template <size_t N, size_t... I> struct __make_sequence : __make_sequence<N - 1, N - 1, I...> {};
template <size_t... I> struct __make_sequence<0, I...> { typedef integer_sequence<size_t, I...> type; };
template <size_t N> using make_index_sequence = typename __make_sequence<N>::type;
template <class... T> using index_sequence_for = make_index_sequence<sizeof...(T)>;
` + u[i:]
	editHeader("utility", "#include <type_traits>\n", "#include <stddef.h>\n#include <type_traits>\n")
	f := sysHeaders["functional"]
	i = strings.LastIndex(f, "}\n#endif")
	sysHeaders["functional"] = f[:i] + `template <int N> struct __placeholder {};
namespace placeholders {
inline constexpr __placeholder<1> _1{};
inline constexpr __placeholder<2> _2{};
inline constexpr __placeholder<3> _3{};
inline constexpr __placeholder<4> _4{};
inline constexpr __placeholder<5> _5{};
inline constexpr __placeholder<6> _6{};
}
template <int N> struct __nth_arg {
	template <class H, class... R> static decltype(auto) __get(H &, R &...r) { return __nth_arg<N - 1>::__get(r...); }
};
template <> struct __nth_arg<1> {
	template <class H, class... R> static H &__get(H &h, R &...) { return h; }
};
template <class A> struct __bound_arg {
	template <class... C> static A &__get(A &a, C &...) { return a; }
};
template <int N> struct __bound_arg<__placeholder<N>> {
	template <class... C> static decltype(auto) __get(__placeholder<N> &, C &...c) { return __nth_arg<N>::__get(c...); }
};
template <class F, class... A> class __bind {
	F __f;
	tuple<A...> __a;
	template <size_t... I, class... C> decltype(auto) __call(integer_sequence<size_t, I...>, C &...c) { return __f(__bound_arg<A>::__get(std::get<I>(__a), c...)...); }

public:
	__bind(const F &f, const A &...a) : __f(f), __a(a...) {}
	template <class... C> decltype(auto) operator()(C &&...c) { return __call(make_index_sequence<sizeof...(A)>(), c...); }
};
template <class F, class... A> __bind<decay_t<F>, decay_t<A>...> bind(F &&f, A &&...a) { return __bind<decay_t<F>, decay_t<A>...>(static_cast<F &&>(f), static_cast<A &&>(a)...); }
` + f[i:]
	editHeader("functional", "#include <memory>\n", "#include <memory>\n#include <tuple>\n")

	al := sysHeaders["algorithm"]
	i = strings.LastIndex(al, "}\n#endif")
	var b5 strings.Builder
	for _, o := range []struct{ tmpl, parm, less string }{{"", "", "%s < %s"}, {", class C", ", C less", "less(%s, %s)"}} {
		lt := func(a, b string) string { return fmt.Sprintf(o.less, a, b) }
		arg := ""
		if o.parm != "" {
			arg = ", less"
		}
		fmt.Fprintf(&b5, `template <class I%[1]s> void push_heap(I first, I last%[2]s) {
	auto i = last - first - 1;
	auto v = static_cast<decltype(*first) &&>(*(first + i));
	typename iterator_traits<I>::value_type x = v;
	while (i > 0) {
		auto up = (i - 1) / 2;
		if (!(%[3]s))
			break;
		*(first + i) = *(first + up);
		i = up;
	}
	*(first + i) = x;
}
template <class I%[1]s> void __sift_heap(I first, ptrdiff_t i, ptrdiff_t n%[2]s) {
	typename iterator_traits<I>::value_type x = *(first + i);
	for (;;) {
		ptrdiff_t k = 2 * i + 1;
		if (k >= n)
			break;
		if (k + 1 < n && %[4]s)
			k++;
		if (!(%[5]s))
			break;
		*(first + i) = *(first + k);
		i = k;
	}
	*(first + i) = x;
}
template <class I%[1]s> void make_heap(I first, I last%[2]s) {
	ptrdiff_t n = last - first;
	for (ptrdiff_t i = n / 2; i > 0; i--)
		std::__sift_heap(first, i - 1, n%[6]s);
}
template <class I%[1]s> void pop_heap(I first, I last%[2]s) {
	ptrdiff_t n = last - first - 1;
	if (n < 1)
		return;
	std::swap(*first, *(first + n));
	std::__sift_heap(first, 0, n%[6]s);
}
template <class I%[1]s> void sort_heap(I first, I last%[2]s) {
	for (; last - first > 1; --last)
		std::pop_heap(first, last%[6]s);
}
`, o.tmpl, o.parm, lt("*(first + up)", "x"), lt("*(first + k)", "*(first + (k + 1))"), lt("x", "*(first + k)"), arg)
	}
	var defs []string
	body := strings.ReplaceAll(b5.String(), "	auto v = static_cast<decltype(*first) &&>(*(first + i));\n	typename iterator_traits<I>::value_type x = v;\n", "	typename iterator_traits<I>::value_type x = *(first + i);\n")
	for _, f := range []string{"nth_element"} {
		if !strings.Contains(al, " "+f+"(") {
			body += `template <class I> void nth_element(I first, I, I last) { std::sort(first, last); }
template <class I, class C> void nth_element(I first, I, I last, C less) { std::sort(first, last, less); }
`
		}
	}
	for name, def := range map[string]string{
		"partition": `template <class I, class P> I partition(I first, I last, P pred) {
	for (;;) {
		while (first != last && pred(*first))
			++first;
		if (first == last)
			return first;
		--last;
		while (first != last && !pred(*last))
			--last;
		if (first == last)
			return first;
		std::swap(*first, *last);
		++first;
	}
}
`,
		"copy_backward": `template <class I, class J> J copy_backward(I first, I last, J out) {
	while (first != last)
		*--out = *--last;
	return out;
}
`,
		"move_backward": `template <class I, class J> J move_backward(I first, I last, J out) {
	while (first != last)
		*--out = std::move(*--last);
	return out;
}
`,
		"generate": `template <class I, class F> void generate(I first, I last, F f) {
	for (; first != last; ++first)
		*first = f();
}
`,
		"replace_if": `template <class I, class P, class T> void replace_if(I first, I last, P pred, const T &v) {
	for (; first != last; ++first)
		if (pred(*first))
			*first = v;
}
`,
		"search": `template <class I, class J> I search(I first, I last, J from, J to) {
	for (;; ++first) {
		I i = first;
		for (J j = from;; ++i, ++j) {
			if (j == to)
				return first;
			if (i == last)
				return last;
			if (!(*i == *j))
				break;
		}
	}
}
`,
		"is_sorted": `template <class I> bool is_sorted(I first, I last) {
	if (first == last)
		return true;
	for (I next = first; ++next != last; first = next)
		if (*next < *first)
			return false;
	return true;
}
template <class I, class C> bool is_sorted(I first, I last, C less) {
	if (first == last)
		return true;
	for (I next = first; ++next != last; first = next)
		if (less(*next, *first))
			return false;
	return true;
}
`,
		"lexicographical_compare": `template <class I, class J> bool lexicographical_compare(I a, I aend, J b, J bend) {
	for (; a != aend && b != bend; ++a, ++b) {
		if (*a < *b)
			return true;
		if (*b < *a)
			return false;
	}
	return a == aend && b != bend;
}
`,
		"equal_range": `template <class I, class T> pair<I, I> equal_range(I first, I last, const T &v) { return pair<I, I>(std::lower_bound(first, last, v), std::upper_bound(first, last, v)); }
template <class I, class T, class C> pair<I, I> equal_range(I first, I last, const T &v, C less) { return pair<I, I>(std::lower_bound(first, last, v, less), std::upper_bound(first, last, v, less)); }
`,
		"adjacent_find": `template <class I> I adjacent_find(I first, I last) {
	if (first == last)
		return last;
	for (I next = first; ++next != last; first = next)
		if (*first == *next)
			return first;
	return last;
}
`,
		"set_difference": `template <class I, class J, class O> O set_difference(I a, I aend, J b, J bend, O out) {
	while (a != aend) {
		if (b == bend || *a < *b) {
			*out = *a;
			++out;
			++a;
		} else {
			if (!(*b < *a))
				++a;
			++b;
		}
	}
	return out;
}
`,
	} {
		if !strings.Contains(al, " "+name+"(") {
			defs = append(defs, def)
		}
	}
	slices.Sort(defs)
	sysHeaders["algorithm"] = al[:i] + body + strings.Join(defs, "") + al[i:]
	if !strings.Contains(sysHeaders["algorithm"], "#include <iterator>") {
		editHeader("algorithm", "#include <utility>\n", "#include <utility>\n#include <iterator>\n")
	}
}
