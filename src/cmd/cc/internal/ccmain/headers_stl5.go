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
struct __forward_tag {};
template <> class tuple<> {
public:
	constexpr explicit tuple(__forward_tag) noexcept {}
	constexpr tuple() noexcept {}
};
// (The last is no base of its own: it has no empty one.)
template <class H>
class tuple<H> {
public:
	H __h;
	constexpr tuple(__forward_tag, H h) : __h(static_cast<H &&>(h)) {}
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
	constexpr tuple(__forward_tag, H h, R... r) : tuple<R...>(__forward_tag(), static_cast<R &&>(r)...), __h(static_cast<H &&>(h)) {}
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
template <class... T> constexpr tuple<T &&...> forward_as_tuple(T &&...a) noexcept { return tuple<T &&...>(__forward_tag(), static_cast<T &&>(a)...); }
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
	editHeader("utility", "#include <type_traits>\n", "#include <stddef.h>\n#include <type_traits>\n")
	f := sysHeaders["functional"]
	i = strings.LastIndex(f, "}\n#endif")
	sysHeaders["functional"] = f[:i] + `template <class M, class O, class... A> decltype(auto) __invoke_member(M m, O &&o, A &&...a) {
	if constexpr (is_pointer_v<decay_t<O>>)
		return (o->*m)(static_cast<A &&>(a)...);
	else
		return (o.*m)(static_cast<A &&>(a)...);
}
template <class F, class... A> decltype(auto) invoke(F &&f, A &&...a) {
	if constexpr (is_member_function_pointer_v<decay_t<F>>)
		return std::__invoke_member(f, static_cast<A &&>(a)...);
	else
		return f(static_cast<A &&>(a)...);
}
template <int N> struct __placeholder {};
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
	template <size_t... I, class... C> decltype(auto) __call(integer_sequence<size_t, I...>, C &...c) { return std::invoke(__f, __bound_arg<A>::__get(std::get<I>(__a), c...)...); }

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

	sysHeaders["ratio"] = `#ifndef __CC_RATIO
#define __CC_RATIO
#include <stdint.h>
namespace std {
constexpr intmax_t __ratio_gcd(intmax_t a, intmax_t b) { return b == 0 ? a : __ratio_gcd(b, a % b); }
template <intmax_t N, intmax_t D = 1> struct ratio {
	static constexpr intmax_t num = N / __ratio_gcd(N, D);
	static constexpr intmax_t den = D / __ratio_gcd(N, D);
	typedef ratio<num, den> type;
};
typedef ratio<1, 1000000000> nano;
typedef ratio<1, 1000000> micro;
typedef ratio<1, 1000> milli;
typedef ratio<1000, 1> kilo;
typedef ratio<1000000, 1> mega;
template <class A, class B> using ratio_divide = typename ratio<A::num * B::den, A::den * B::num>::type;
template <class A, class B> using ratio_multiply = typename ratio<A::num * B::num, A::den * B::den>::type;
}
#endif
`
	sysHeaders["chrono"] = `#ifndef __CC_CHRONO
#define __CC_CHRONO
#include <stdint.h>
#include <time.h>
#include <ratio>
#include <type_traits>
namespace std {
namespace chrono {
template <class R, class P = ratio<1>> class duration;
template <class D, class R, class P> constexpr D duration_cast(const duration<R, P> &d);
template <class R, class P>
class duration {
	R __c;

public:
	typedef R rep;
	typedef P period;
	constexpr duration() : __c(0) {}
	template <class R2, class = enable_if_t<is_arithmetic_v<R2>>> constexpr explicit duration(const R2 &c) : __c(static_cast<R>(c)) {}
	template <class R2, class P2> constexpr duration(const duration<R2, P2> &d) : __c(duration_cast<duration>(d).count()) {}
	constexpr R count() const { return __c; }
	constexpr duration operator-() const { return duration(-__c); }
	duration &operator+=(const duration &o) {
		__c += o.__c;
		return *this;
	}
	duration &operator-=(const duration &o) {
		__c -= o.__c;
		return *this;
	}
	duration &operator*=(const R &o) {
		__c *= o;
		return *this;
	}
	duration &operator/=(const R &o) {
		__c /= o;
		return *this;
	}
	static constexpr duration zero() { return duration(0); }
};
typedef duration<int64_t, nano> nanoseconds;
typedef duration<int64_t, micro> microseconds;
typedef duration<int64_t, milli> milliseconds;
typedef duration<int64_t> seconds;
typedef duration<int64_t, ratio<60>> minutes;
typedef duration<int64_t, ratio<3600>> hours;
template <class D, class R, class P> constexpr D duration_cast(const duration<R, P> &d) {
	typedef ratio_divide<P, typename D::period> F;
	if constexpr (is_floating_point_v<R> || is_floating_point_v<typename D::rep>)
		return D(static_cast<typename D::rep>((double)d.count() * (double)F::num / (double)F::den));
	else
		return D(static_cast<typename D::rep>((int64_t)d.count() * F::num / F::den));
}
template <class R, class P> constexpr duration<R, P> operator+(const duration<R, P> &a, const duration<R, P> &b) { return duration<R, P>(a.count() + b.count()); }
template <class R, class P> constexpr duration<R, P> operator-(const duration<R, P> &a, const duration<R, P> &b) { return duration<R, P>(a.count() - b.count()); }
template <class R, class P> constexpr duration<R, P> operator*(const duration<R, P> &a, int64_t b) { return duration<R, P>(a.count() * b); }
template <class R, class P> constexpr duration<R, P> operator/(const duration<R, P> &a, int64_t b) { return duration<R, P>(a.count() / b); }
template <class R, class P, class R2, class P2> constexpr bool operator==(const duration<R, P> &a, const duration<R2, P2> &b) { return duration_cast<nanoseconds>(a).count() == duration_cast<nanoseconds>(b).count(); }
template <class R, class P, class R2, class P2> constexpr bool operator!=(const duration<R, P> &a, const duration<R2, P2> &b) { return !(a == b); }
template <class R, class P, class R2, class P2> constexpr bool operator<(const duration<R, P> &a, const duration<R2, P2> &b) { return duration_cast<nanoseconds>(a).count() < duration_cast<nanoseconds>(b).count(); }
template <class R, class P, class R2, class P2> constexpr bool operator>(const duration<R, P> &a, const duration<R2, P2> &b) { return b < a; }
template <class R, class P, class R2, class P2> constexpr bool operator<=(const duration<R, P> &a, const duration<R2, P2> &b) { return !(b < a); }
template <class R, class P, class R2, class P2> constexpr bool operator>=(const duration<R, P> &a, const duration<R2, P2> &b) { return !(a < b); }
template <class C, class D = typename C::duration>
class time_point {
	D __d;

public:
	typedef C clock;
	typedef D duration;
	typedef typename D::rep rep;
	typedef typename D::period period;
	constexpr time_point() : __d() {}
	constexpr explicit time_point(const D &d) : __d(d) {}
	constexpr D time_since_epoch() const { return __d; }
	time_point &operator+=(const D &d) {
		__d += d;
		return *this;
	}
};
template <class C, class D, class R, class P> constexpr time_point<C, D> operator+(const time_point<C, D> &t, const duration<R, P> &d) { return time_point<C, D>(t.time_since_epoch() + duration_cast<D>(d)); }
template <class C, class D, class R, class P> constexpr time_point<C, D> operator-(const time_point<C, D> &t, const duration<R, P> &d) { return time_point<C, D>(t.time_since_epoch() - duration_cast<D>(d)); }
template <class C, class D> constexpr D operator-(const time_point<C, D> &a, const time_point<C, D> &b) { return a.time_since_epoch() - b.time_since_epoch(); }
template <class C, class D> constexpr bool operator<(const time_point<C, D> &a, const time_point<C, D> &b) { return a.time_since_epoch() < b.time_since_epoch(); }
template <class C, class D> constexpr bool operator>(const time_point<C, D> &a, const time_point<C, D> &b) { return b < a; }
template <class C, class D> constexpr bool operator<=(const time_point<C, D> &a, const time_point<C, D> &b) { return !(b < a); }
template <class C, class D> constexpr bool operator>=(const time_point<C, D> &a, const time_point<C, D> &b) { return !(a < b); }
template <class C, class D> constexpr bool operator==(const time_point<C, D> &a, const time_point<C, D> &b) { return a.time_since_epoch() == b.time_since_epoch(); }
template <int Id>
struct __clock {
	typedef nanoseconds duration;
	typedef duration::rep rep;
	typedef duration::period period;
	typedef chrono::time_point<__clock> time_point;
	static constexpr bool is_steady = Id == CLOCK_MONOTONIC;
	static time_point now() noexcept {
		struct timespec t;
		clock_gettime(Id, &t);
		return time_point(duration((int64_t)t.tv_sec * 1000000000 + t.tv_nsec));
	}
	static time_t to_time_t(const time_point &t) { return (time_t)(t.time_since_epoch().count() / 1000000000); }
};
typedef __clock<CLOCK_REALTIME> system_clock;
typedef __clock<CLOCK_MONOTONIC> steady_clock;
typedef system_clock high_resolution_clock;
}
}
#endif
`

	editHeader("ostream", "in = 1, out = 2,", "goodbit = 0, eofbit = 1, failbit = 2, badbit = 4, in = 1, out = 2,")
	editHeader("ostream", "	bool good() const { return true; }\n	bool fail() const { return false; }\n	explicit operator bool() const { return true; }\n", `	bool good() const { return !__failed; }
	bool bad() const { return false; }
	bool fail() const { return __failed; }
	explicit operator bool() const { return !__failed; }
	bool operator!() const { return __failed; }
	void clear() { __failed = false; }
	void imbue(const locale &) {}
`)
	editHeader("ostream", "	FILE *__f;\n", "	FILE *__f;\n	bool __failed = false;\n")
	editHeader("ostream", "namespace std {\nclass ios_base {", "#include <locale>\nnamespace std {\nclass ios_base {")
	editHeader("ostream", "typedef basic_ostream<char> ostream;\n", "typedef basic_ostream<char> ostream;\ntypedef ios_base ios;\n")
	// There is one locale, C's.
	sysHeaders["locale"] = `#ifndef __CC_LOCALE
#define __CC_LOCALE
#include <ctype.h>
namespace std {
class locale {
public:
	locale() {}
	explicit locale(const char *) {}
	static const locale &classic() {
		static locale l;
		return l;
	}
};
template <class C> bool isspace(C c, const locale &) { return ::isspace((unsigned char)c) != 0; }
template <class C> bool isdigit(C c, const locale &) { return ::isdigit((unsigned char)c) != 0; }
template <class C> bool isalpha(C c, const locale &) { return ::isalpha((unsigned char)c) != 0; }
template <class C> bool isalnum(C c, const locale &) { return ::isalnum((unsigned char)c) != 0; }
template <class C> C tolower(C c, const locale &) { return (C)::tolower((unsigned char)c); }
template <class C> C toupper(C c, const locale &) { return (C)::toupper((unsigned char)c); }
}
#endif
`
	// An input stream reads a string, or a file that is read whole.
	sysHeaders["istream"] = `#ifndef __CC_ISTREAM
#define __CC_ISTREAM
#include <stdlib.h>
#include <ctype.h>
#include <errno.h>
#include <string>
#include <ostream>
namespace std {
template <class C, class Tr = char_traits<C>>
class basic_istream : public ios_base {
protected:
	basic_string<C> __in;
	size_t __pos;
	int __state;
	long __count;
	void __space() {
		while (__pos < __in.size() && ::isspace((unsigned char)__in[__pos]))
			__pos++;
	}
	template <class F> void __parse(F f) {
		if (__state != 0) {
			__state |= failbit;
			return;
		}
		__space();
		const char *s = __in.c_str() + __pos;
		char *e = nullptr;
		errno = 0;
		f(s, &e);
		if (e == s)
			__state |= failbit;
		__pos += e - s;
		if (__pos >= __in.size())
			__state |= eofbit;
	}
	template <class I> void __integer(I &v) {
		int base = (__flags & hex) ? 16 : (__flags & oct) ? 8 : 10;
		__parse([&](const char *s, char **e) {
			if ((I)-1 < (I)0)
				v = (I)strtoll(s, e, base);
			else
				v = (I)strtoull(s, e, base);
		});
	}

public:
	typedef C char_type;
	basic_istream() : __pos(0), __state(0), __count(0) {}
	virtual ~basic_istream() {}
	bool good() const { return __state == 0; }
	bool eof() const { return (__state & eofbit) != 0; }
	bool fail() const { return (__state & (failbit | badbit)) != 0; }
	bool bad() const { return (__state & badbit) != 0; }
	explicit operator bool() const { return !fail(); }
	bool operator!() const { return fail(); }
	int rdstate() const { return __state; }
	void clear(int s = 0) { __state = s; }
	void setstate(int s) { __state |= s; }
	void imbue(const locale &) {}
	long gcount() const { return __count; }
	// (What is left, to be written to another stream.)
	basic_string<C> rdbuf() {
		basic_string<C> s(__in.data() + __pos, __in.size() - __pos);
		__pos = __in.size();
		return s;
	}
	int peek() { return __pos < __in.size() ? (unsigned char)__in[__pos] : -1; }
	int get() {
		if (__pos < __in.size()) {
			__count = 1;
			return (unsigned char)__in[__pos++];
		}
		__count = 0;
		__state |= eofbit | failbit;
		return -1;
	}
	basic_istream &get(C &c) {
		int v = get();
		if (v >= 0)
			c = (C)v;
		return *this;
	}
	basic_istream &unget() {
		if (__pos > 0)
			__pos--;
		return *this;
	}
	basic_istream &read(C *p, long n) {
		long have = (long)(__in.size() - __pos);
		__count = n < have ? n : have;
		for (long i = 0; i < __count; i++)
			p[i] = __in[__pos++];
		if (__count < n)
			__state |= eofbit | failbit;
		return *this;
	}
	basic_istream &seekg(long pos) {
		__pos = (size_t)pos;
		__state &= ~eofbit;
		return *this;
	}
	basic_istream &seekg(long off, seekdir dir) { return seekg((dir == beg ? 0 : dir == cur ? (long)__pos : (long)__in.size()) + off); }
	long tellg() const { return (long)__pos; }
	basic_istream &operator>>(basic_istream &(*f)(basic_istream &)) { return f(*this); }
	basic_istream &operator>>(ios_base &(*f)(ios_base &)) {
		f(*this);
		return *this;
	}
	basic_istream &operator>>(double &v) {
		__parse([&](const char *s, char **e) { v = strtod(s, e); });
		if (errno == ERANGE)
			__state |= failbit;
		return *this;
	}
	basic_istream &operator>>(float &v) {
		__parse([&](const char *s, char **e) { v = strtof(s, e); });
		if (errno == ERANGE)
			__state |= failbit;
		return *this;
	}
	basic_istream &operator>>(short &v) {
		__integer(v);
		return *this;
	}
	basic_istream &operator>>(unsigned short &v) {
		__integer(v);
		return *this;
	}
	basic_istream &operator>>(int &v) {
		__integer(v);
		return *this;
	}
	basic_istream &operator>>(unsigned &v) {
		__integer(v);
		return *this;
	}
	basic_istream &operator>>(long &v) {
		__integer(v);
		return *this;
	}
	basic_istream &operator>>(unsigned long &v) {
		__integer(v);
		return *this;
	}
	basic_istream &operator>>(long long &v) {
		__integer(v);
		return *this;
	}
	basic_istream &operator>>(unsigned long long &v) {
		__integer(v);
		return *this;
	}
	basic_istream &operator>>(C &c) {
		__space();
		return get(c);
	}
	basic_istream &operator>>(basic_string<C> &s) {
		__space();
		s.clear();
		while (__pos < __in.size() && !::isspace((unsigned char)__in[__pos]))
			s.push_back(__in[__pos++]);
		if (__pos >= __in.size())
			__state |= eofbit;
		if (s.empty())
			__state |= failbit;
		return *this;
	}
	basic_istream &__line(basic_string<C> &s, C delim) {
		s.clear();
		if (__pos >= __in.size()) {
			__state |= eofbit | failbit;
			return *this;
		}
		while (__pos < __in.size()) {
			C c = __in[__pos++];
			if (c == delim)
				return *this;
			s.push_back(c);
		}
		__state |= eofbit;
		return *this;
	}
};
typedef basic_istream<char> istream;
inline istream &getline(istream &is, string &s, char delim = '\n') { return is.__line(s, delim); }
inline istream &ws(istream &is) {
	while (is.peek() >= 0 && ::isspace(is.peek()))
		is.get();
	return is;
}
}
#endif
`
	editHeader("iosfwd", "typedef basic_ostream<char> ostream;\n", `typedef basic_ostream<char> ostream;
template <class C, class Tr> class basic_istream;
typedef basic_istream<char, char_traits<char>> istream;
`)
	editHeader("istream", "template <class C, class Tr = char_traits<C>>\nclass basic_istream", "template <class C, class Tr>\nclass basic_istream")
	editHeader("istream", "typedef basic_istream<char> istream;\n", "")
	sysHeaders["sstream"] = `#ifndef __CC_SSTREAM
#define __CC_SSTREAM
#include <ostream>
#include <istream>
namespace std {
template <class C, class Tr = char_traits<C>, class A = allocator<C>>
class basic_ostringstream : public basic_ostream<C, Tr> {
	basic_string<C> __buf;
	typedef basic_string<C, Tr, A> __string;

public:
	basic_ostringstream() { this->__str = &__buf; }
	explicit basic_ostringstream(const __string &s) : __buf(s.data(), s.size()) { this->__str = &__buf; }
	basic_ostringstream(const basic_ostringstream &) = delete;
	__string str() const { return __string(__buf.data(), __buf.size()); }
	void str(const __string &s) { __buf.assign(s.data(), s.size()); }
};
template <class C, class Tr = char_traits<C>, class A = allocator<C>>
class basic_istringstream : public basic_istream<C, Tr> {
	typedef basic_string<C, Tr, A> __string;

public:
	basic_istringstream() {}
	explicit basic_istringstream(const __string &s) { str(s); }
	__string str() const { return __string(this->__in.data(), this->__in.size()); }
	void str(const __string &s) {
		this->__in.assign(s.data(), s.size());
		this->__pos = 0;
	}
};
// One that is written and read: what is written goes to the end of the
// string that is read. (It is no ostream itself, but converts to one.)
template <class C, class Tr = char_traits<C>, class A = allocator<C>>
class basic_stringstream : public basic_istream<C, Tr> {
	class __out : public basic_ostream<C, Tr> {
	public:
		explicit __out(basic_string<C> *s) { this->__str = s; }
	};
	__out __o;
	typedef basic_string<C, Tr, A> __string;

public:
	basic_stringstream() : __o(&this->__in) {}
	explicit basic_stringstream(int) : __o(&this->__in) {}
	explicit basic_stringstream(const __string &s) : __o(&this->__in) { str(s); }
	basic_stringstream(const basic_stringstream &) = delete;
	operator basic_ostream<C, Tr> &() { return __o; }
	__string str() const { return __string(this->__in.data(), this->__in.size()); }
	void str(const __string &s) {
		this->__in.assign(s.data(), s.size());
		this->__pos = 0;
	}
	basic_stringstream &write(const C *s, long n) {
		__o.write(s, n);
		return *this;
	}
	basic_stringstream &put(C c) {
		__o.put(c);
		return *this;
	}
	basic_stringstream &flush() { return *this; }
	long tellp() const { return (long)this->__in.size(); }
	using basic_istream<C, Tr>::precision;
	int precision(int n) { return __o.precision(n); }
	basic_stringstream &operator<<(basic_ostream<C, Tr> &(*f)(basic_ostream<C, Tr> &)) {
		f(__o);
		return *this;
	}
	basic_stringstream &operator<<(ios_base &(*f)(ios_base &)) {
		f(__o);
		return *this;
	}
	template <class T> basic_stringstream &operator<<(const T &v) {
		__o << v;
		return *this;
	}
};
typedef basic_ostringstream<char> ostringstream;
typedef basic_stringstream<char> stringstream;
typedef basic_istringstream<char> istringstream;
}
#endif
`
	sysHeaders["fstream"] = `#ifndef __CC_FSTREAM
#define __CC_FSTREAM
#include <stdio.h>
#include <ostream>
#include <istream>
namespace std {
class ofstream : public ostream {
public:
	ofstream() {}
	explicit ofstream(const char *name, ios_base::openmode m = ios_base::out) { open(name, m); }
	explicit ofstream(const string &name, ios_base::openmode m = ios_base::out) { open(name.c_str(), m); }
	~ofstream() { close(); }
	void open(const char *name, ios_base::openmode m = ios_base::out) {
		close();
		__f = fopen(name, (m & ios_base::app) ? "ab" : "wb");
		__failed = __f == nullptr;
	}
	void open(const string &name, ios_base::openmode m = ios_base::out) { open(name.c_str(), m); }
	bool is_open() const { return __f != nullptr; }
	void close() {
		if (__f)
			fclose(__f);
		__f = nullptr;
	}
};
class ifstream : public istream {
	bool __open = false;

public:
	ifstream() {}
	explicit ifstream(const char *name, ios_base::openmode m = ios_base::in) { open(name, m); }
	explicit ifstream(const string &name, ios_base::openmode m = ios_base::in) { open(name.c_str(), m); }
	void open(const char *name, ios_base::openmode = ios_base::in) {
		__in.clear();
		__pos = 0;
		FILE *f = fopen(name, "rb");
		__open = f != nullptr;
		if (!f) {
			__state |= failbit;
			return;
		}
		char b[4096];
		for (size_t n; (n = fread(b, 1, sizeof b, f)) > 0;)
			__in.append(b, n);
		fclose(f);
	}
	void open(const string &name, ios_base::openmode m = ios_base::in) { open(name.c_str(), m); }
	bool is_open() const { return __open; }
	void close() { __open = false; }
};
}
#endif
`

	// The unordered containers with equal keys, which are in the list in
	// the order they came.
	um := sysHeaders["unordered_map"]
	b, end = strings.Index(um, "template <class K, class T, class H"), strings.LastIndex(um, "}\n#endif")
	mu := strings.ReplaceAll(um[b:end], "unordered_map", "unordered_multimap")
	ib = strings.Index(mu, "	T &operator[]")
	ie = strings.Index(mu, "	using __base::erase;")
	mu = mu[:ib] + `	iterator insert(const value_type &v) { return emplace(v); }
	template <class I> void insert(I first, I last) {
		for (; first != last; ++first)
			emplace(*first);
	}
	template <class... Args> iterator emplace(Args &&...args) {
		__node *n = this->__alloc();
		new ((void *)&n->__v) value_type(static_cast<Args &&>(args)...);
		n->__h = H()(n->__v.first);
		this->__link_equal(n);
		return iterator(n);
	}
	__node *__first(const K &k) const {
		__node *n = this->__find(k);
		while (n && n->__prev && E()(n->__prev->__v.first, k))
			n = n->__prev;
		return n;
	}
	pair<iterator, iterator> equal_range(const K &k) {
		__node *n = __first(k), *e = n;
		while (e && E()(e->__v.first, k))
			e = e->__next;
		return pair<iterator, iterator>(iterator(n), iterator(e));
	}
	pair<const_iterator, const_iterator> equal_range(const K &k) const {
		__node *n = __first(k), *e = n;
		while (e && E()(e->__v.first, k))
			e = e->__next;
		return pair<const_iterator, const_iterator>(const_iterator(n), const_iterator(e));
	}
	size_t count(const K &k) const {
		size_t c = 0;
		for (__node *n = __first(k); n && E()(n->__v.first, k); n = n->__next)
			c++;
		return c;
	}
` + mu[ie:]
	mu = strings.Replace(mu, "	using __base::erase;", "	size_t erase(const K &k) {\n		size_t c = 0;\n		for (__node *n; (n = this->__find(k)) != nullptr; c++)\n			this->__erase(n);\n		return c;\n	}", 1)
	sysHeaders["unordered_map"] = um[:end] + mu + um[end:]
	// A node after the ones with its key, if there are any: they are
	// together in the list. (Which of them is found first is not said.)
	editHeader("__go_map", "	static __node *__alloc() { return (__node *)::operator new(sizeof(__node)); }\n	void __drop(__node *n) {\n		n->__v.~V();\n		::operator delete(n);\n	}\n\npublic:\n	template <class R>\n	class __iter {\n	public:\n		__node *__p;\n		typedef forward_iterator_tag", `	void __link_equal(__node *n) {
		__node *f = __find(GetKey()(n->__v));
		if (!f) {
			__link(n);
			return;
		}
		while (f->__next && E()(GetKey()(f->__next->__v), GetKey()(n->__v)))
			f = f->__next;
		__link(n);
		if (__tail == f->__next)
			return;
		n->__prev->__next = nullptr;
		__tail = n->__prev;
		n->__prev = f;
		n->__next = f->__next;
		f->__next->__prev = n;
		f->__next = n;
	}
	static __node *__alloc() { return (__node *)::operator new(sizeof(__node)); }
	void __drop(__node *n) {
		n->__v.~V();
		::operator delete(n);
	}

public:
	template <class R>
	class __iter {
	public:
		__node *__p;
		typedef forward_iterator_tag`)
	editHeader("random", "#include <limits>\n", "#include <limits>\n#include <string>\n")

	sysHeaders["sys/prctl.h"] = `#ifndef __CC_SYS_PRCTL_H
#define __CC_SYS_PRCTL_H
#include <errno.h>
#define PR_SET_NAME 15
#define PR_GET_NAME 16
#ifdef __cplusplus
extern "C" {
#endif
// A thread is a goroutine: it has no name.
static inline int prctl(int op, ...) {
	if (op == PR_SET_NAME)
		return 0;
	errno = EINVAL;
	return -1;
}
#ifdef __cplusplus
}
#endif
#endif
`

	editHeader("ostream", "	typedef int openmode;\n", "	typedef int openmode;\n	enum seekdir { beg, cur, end };\n	typedef int iostate;\n")
	editHeader("ostream", "namespace std {\nclass ios_base {", "namespace std {\ntypedef long streamoff;\ntypedef long streampos;\ntypedef long streamsize;\nclass ios_base {")
	// What is a string_view, or converts to one: another kind of string.
	const svArg = "template <class S, class = enable_if_t<is_convertible_v<const S &, basic_string_view<C, Tr>> && !is_convertible_v<const S &, const C *>>> "
	editHeader("string", "	basic_string &operator=(C c) {", "	"+svArg+`basic_string &operator=(const S &o) {
		basic_string_view<C, Tr> v = o;
		basic_string t(v.data(), v.size());
		__go_SliceSwap(&__s, &t.__s);
		return *this;
	}
	`+svArg+`basic_string &operator+=(const S &o) {
		basic_string_view<C, Tr> v = o;
		__add(v.data(), v.size());
		return *this;
	}
	`+svArg+`basic_string &append(const S &o) { return *this += o; }
	`+svArg+`size_t find(const S &o, size_t pos = 0) const {
		basic_string_view<C, Tr> v = o;
		return basic_string_view<C, Tr>(*this).find(v, pos);
	}
	`+svArg+`basic_string &replace(size_t pos, size_t n, const S &o) {
		basic_string_view<C, Tr> v = o;
		return replace(pos, n, v.data(), v.size());
	}
	basic_string &operator=(C c) {`)

	// pair's members made in place, of tuples' elements.
	editHeader("utility", "template <class T1, class T2>\nstruct pair {", `struct piecewise_construct_t { explicit piecewise_construct_t() = default; };
inline constexpr piecewise_construct_t piecewise_construct{};
template <class T, T... I> struct integer_sequence {
	typedef T value_type;
	static constexpr size_t size() noexcept { return sizeof...(I); }
};
template <size_t... I> using index_sequence = integer_sequence<size_t, I...>;
template <size_t N, size_t... I> struct __make_sequence : __make_sequence<N - 1, N - 1, I...> {};
template <size_t... I> struct __make_sequence<0, I...> { typedef integer_sequence<size_t, I...> type; };
template <size_t N> using make_index_sequence = typename __make_sequence<N>::type;
template <class... T> using index_sequence_for = make_index_sequence<sizeof...(T)>;
template <class... T> class tuple;
template <class T1, class T2>
struct pair {
	template <class... A, class... B> pair(piecewise_construct_t, tuple<A...> a, tuple<B...> b) : pair(a, b, make_index_sequence<sizeof...(A)>(), make_index_sequence<sizeof...(B)>()) {}
	template <class... A, class... B, size_t... I, size_t... J> pair(tuple<A...> &a, tuple<B...> &b, integer_sequence<size_t, I...>, integer_sequence<size_t, J...>) : first(static_cast<A &&>(std::get<I>(a))...), second(static_cast<B &&>(std::get<J>(b))...) {}`)

	// An intptr_t may be a pointer: an atomic one is kept as a void *.
	var caps strings.Builder
	for _, t := range []string{"intptr_t", "uintptr_t"} {
		fmt.Fprintf(&caps, `template <>
struct atomic<%[1]s> {
	typedef %[1]s value_type;
	void *__v;
	atomic() noexcept = default;
	atomic(%[1]s v) noexcept : __v((void *)v) {}
	atomic(const atomic &) = delete;
	atomic &operator=(const atomic &) = delete;
	static constexpr bool is_always_lock_free = true;
	bool is_lock_free() const noexcept { return true; }
	%[1]s load(memory_order = memory_order_seq_cst) const noexcept { return (%[1]s)__cc_atomic_load(const_cast<void **>(&__v)); }
	void store(%[1]s v, memory_order = memory_order_seq_cst) noexcept { __cc_atomic_store(&__v, (void *)v); }
	%[1]s exchange(%[1]s v, memory_order = memory_order_seq_cst) noexcept { return (%[1]s)__cc_atomic_fetch(&__v, '=', (void *)v); }
	bool compare_exchange_strong(%[1]s &e, %[1]s d, memory_order = memory_order_seq_cst, memory_order = memory_order_seq_cst) noexcept {
		void *x = (void *)e;
		bool r = __cc_atomic_cmpxchg(&__v, &x, (void *)d);
		e = (%[1]s)x;
		return r;
	}
	bool compare_exchange_weak(%[1]s &e, %[1]s d, memory_order = memory_order_seq_cst, memory_order = memory_order_seq_cst) noexcept { return compare_exchange_strong(e, d); }
`, t)
		for _, o := range []struct{ name, op string }{{"add", "+"}, {"sub", "-"}, {"and", "&"}, {"or", "|"}, {"xor", "^"}} {
			fmt.Fprintf(&caps, `	%[1]s fetch_%[2]s(%[1]s v, memory_order = memory_order_seq_cst) noexcept {
		%[1]s o = load();
		while (!compare_exchange_strong(o, o %[3]s v)) {
		}
		return o;
	}
	%[1]s operator%[3]s=(%[1]s v) noexcept { return fetch_%[2]s(v) %[3]s v; }
`, t, o.name, o.op)
		}
		fmt.Fprintf(&caps, `	operator %[1]s() const noexcept { return load(); }
	%[1]s operator=(%[1]s v) noexcept {
		store(v);
		return v;
	}
	%[1]s operator++() noexcept { return fetch_add(1) + 1; }
	%[1]s operator++(int) noexcept { return fetch_add(1); }
	%[1]s operator--() noexcept { return fetch_sub(1) - 1; }
	%[1]s operator--(int) noexcept { return fetch_sub(1); }
};
`, t)
	}
	at0 := sysHeaders["atomic"]
	i = strings.Index(at0, "typedef atomic<intptr_t>")
	sysHeaders["atomic"] = at0[:i] + caps.String() + at0[i:]
	st := sysHeaders["string"]
	i = strings.LastIndex(st, "}\n#endif")
	sysHeaders["string"] = st[:i] + `template <class C, class Tr, class A> bool operator==(const basic_string<C, Tr, A> &a, basic_string_view<C, Tr> b) { return basic_string_view<C, Tr>(a.data(), a.size()).compare(b) == 0; }
template <class C, class Tr, class A> bool operator==(basic_string_view<C, Tr> a, const basic_string<C, Tr, A> &b) { return a.compare(basic_string_view<C, Tr>(b.data(), b.size())) == 0; }
template <class C, class Tr, class A> bool operator!=(const basic_string<C, Tr, A> &a, basic_string_view<C, Tr> b) { return !(a == b); }
template <class C, class Tr, class A> bool operator!=(basic_string_view<C, Tr> a, const basic_string<C, Tr, A> &b) { return !(a == b); }
template <class C, class Tr> bool operator==(basic_string_view<C, Tr> a, const C *b) { return a.compare(basic_string_view<C, Tr>(b)) == 0; }
template <class C, class Tr> bool operator!=(basic_string_view<C, Tr> a, const C *b) { return a.compare(basic_string_view<C, Tr>(b)) != 0; }
template <class C, class Tr> bool operator==(const C *a, basic_string_view<C, Tr> b) { return b == a; }
` + st[i:]

	editHeader("list", "	void push_back(const T &v) { emplace(end(), v); }\n", `	template <class I, class = enable_if_t<!is_integral_v<I>>> iterator insert(const_iterator pos, I first, I last) {
		iterator r = iterator(pos.__p, this);
		for (bool one = false; first != last; ++first) {
			iterator i = emplace(pos, *first);
			if (!one)
				r = i;
			one = true;
		}
		return r;
	}
	void push_back(const T &v) { emplace(end(), v); }
`)
	editHeader("ostream", "inline ios_base &boolalpha(", `inline ios_base &left(ios_base &b) {
	b.setf(ios_base::left, ios_base::adjustfield);
	return b;
}
inline ios_base &right(ios_base &b) {
	b.setf(ios_base::right, ios_base::adjustfield);
	return b;
}
inline ios_base &internal(ios_base &b) {
	b.setf(ios_base::internal, ios_base::adjustfield);
	return b;
}
inline ios_base &noboolalpha(ios_base &b) {
	b.unsetf(ios_base::boolalpha);
	return b;
}
inline ios_base &uppercase(ios_base &b) {
	b.setf(ios_base::uppercase);
	return b;
}
inline ios_base &showbase(ios_base &b) {
	b.setf(ios_base::showbase);
	return b;
}
inline ios_base &boolalpha(`)
	editHeader("ostream", "floatfield = 24, basefield = 7;", "floatfield = 24, basefield = 7,\n		left = 128, right = 256, internal = 512, adjustfield = 896, uppercase = 1024, showbase = 2048;")
	editHeader("ostream", `	void __put(const char *s, size_t n) {
		for (int i = (int)n; i < __width; i++) {
			if (__f)
				fputc(__fill, __f);
			else if (__str)
				__str->push_back(__fill);
		}
		__width = 0;
		if (__f)
			fwrite(s, 1, n, __f);
		else if (__str)
			__str->append(s, n);
	}
`, `	void __pad(int n) {
		for (; n > 0; n--) {
			if (__f)
				fputc(__fill, __f);
			else if (__str)
				__str->push_back(__fill);
		}
	}
	void __put(const char *s, size_t n) {
		int pad = __width - (int)n;
		__width = 0;
		if (!(__flags & left))
			__pad(pad);
		if (__f)
			fwrite(s, 1, n, __f);
		else if (__str)
			__str->append(s, n);
		if (__flags & left)
			__pad(pad);
	}
`)
	ii := `	pair<iterator, bool> insert(K &&k) {
		__node *n = this->__find(k);
		if (n)
			return pair<iterator, bool>(iterator(n, this), false);
		n = this->__alloc();
		new ((void *)&n->__v) K(static_cast<K &&>(k));
		this->__put(this->__upper(n->__v), n);
		return pair<iterator, bool>(iterator(n, this), true);
	}
	iterator insert(const_iterator, const K &k) { return insert(k).first; }`
	editHeader("set", "	iterator insert(const_iterator, const K &k) { return insert(k).first; }", ii)
	sysHeaders["sys/timex.h"] = "#ifndef __CC_SYS_TIMEX_H\n#define __CC_SYS_TIMEX_H\n#include <sys/time.h>\n#endif\n"
	sysHeaders["complex"] = `#ifndef __CC_COMPLEX
#define __CC_COMPLEX
#include <cmath>
namespace std {
template <class T> class complex {
	T __r, __i;

public:
	typedef T value_type;
	constexpr complex(const T &r = T(), const T &i = T()) : __r(r), __i(i) {}
	constexpr T real() const { return __r; }
	constexpr T imag() const { return __i; }
};
template <class T> complex<T> operator+(const complex<T> &a, const complex<T> &b) { return complex<T>(a.real() + b.real(), a.imag() + b.imag()); }
template <class T> complex<T> operator-(const complex<T> &a, const complex<T> &b) { return complex<T>(a.real() - b.real(), a.imag() - b.imag()); }
template <class T> complex<T> operator*(const complex<T> &a, const complex<T> &b) { return complex<T>(a.real() * b.real() - a.imag() * b.imag(), a.real() * b.imag() + a.imag() * b.real()); }
template <class T> T abs(const complex<T> &a) { return hypot(a.real(), a.imag()); }
}
#endif
`
	ty := sysHeaders["type_traits"]
	i = strings.LastIndex(ty, "}\n#endif")
	sysHeaders["type_traits"] = ty[:i] + `template <class, class R, class F, class... A> struct __is_invocable_r : false_type {};
template <class R, class F, class... A> struct __is_invocable_r<void_t<decltype(declval<F>()(declval<A>()...))>, R, F, A...>
	: bool_constant<is_void_v<R> || is_convertible_v<decltype(declval<F>()(declval<A>()...)), R>> {};
template <class R, class F, class... A> struct is_invocable_r : __is_invocable_r<void, R, F, A...> {};
template <class R, class F, class... A> inline constexpr bool is_invocable_r_v = is_invocable_r<R, F, A...>::value;
template <class, class F, class... A> struct __is_invocable : false_type {};
template <class F, class... A> struct __is_invocable<void_t<decltype(declval<F>()(declval<A>()...))>, F, A...> : true_type {};
template <class F, class... A> struct is_invocable : __is_invocable<void, F, A...> {};
template <class F, class... A> inline constexpr bool is_invocable_v = is_invocable<F, A...>::value;
` + ty[i:]

	editHeader("string", "	template <class S, class = enable_if_t<is_convertible_v<const S &, basic_string_view<C, Tr>> && !is_convertible_v<const S &, const C *>>> basic_string &operator=(const S &o) {", `	template <class I, class = enable_if_t<!is_integral_v<I>>> basic_string &assign(I first, I last) {
		basic_string t(first, last);
		__go_SliceSwap(&__s, &t.__s);
		return *this;
	}
	template <class S, class = enable_if_t<is_convertible_v<const S &, basic_string_view<C, Tr>> && !is_convertible_v<const S &, const C *>>> basic_string &operator=(const S &o) {`)
	cmp := func(h, tmpl, t string) {
		m := sysHeaders[h]
		i := strings.LastIndex(m, "}\n#endif")
		sysHeaders[h] = m[:i] + strings.ReplaceAll(`template <TMPL> bool operator==(const TYPE &a, const TYPE &b) {
	if (a.size() != b.size())
		return false;
	auto i = a.begin(), j = b.begin();
	for (; i != a.end(); ++i, ++j)
		if (!(*i == *j))
			return false;
	return true;
}
template <TMPL> bool operator!=(const TYPE &a, const TYPE &b) { return !(a == b); }
template <TMPL> bool operator<(const TYPE &a, const TYPE &b) {
	auto i = a.begin(), j = b.begin();
	for (; i != a.end() && j != b.end(); ++i, ++j) {
		if (*i < *j)
			return true;
		if (*j < *i)
			return false;
	}
	return i == a.end() && j != b.end();
}
`, "TYPE", t) + m[i:]
		sysHeaders[h] = strings.ReplaceAll(sysHeaders[h], "TMPL", tmpl)
	}
	cmp("map", "class K, class T, class L, class A", "map<K, T, L, A>")
	cmp("map", "class K, class T, class L, class A", "multimap<K, T, L, A>")
	cmp("set", "class K, class L, class A", "set<K, L, A>")
	cmp("set", "class K, class L, class A", "multiset<K, L, A>")
	cmp("list", "class T, class A", "list<T, A>")

	ty = sysHeaders["type_traits"]
	if !strings.Contains(ty, "extent_v") {
		i = strings.LastIndex(ty, "}\n#endif")
		sysHeaders["type_traits"] = ty[:i] + `template <class T, unsigned N = 0> struct extent : integral_constant<size_t, 0> {};
template <class T> struct extent<T[], 0> : integral_constant<size_t, 0> {};
template <class T, size_t L> struct extent<T[L], 0> : integral_constant<size_t, L> {};
template <class T, size_t L, unsigned N> struct extent<T[L], N> : extent<T, N - 1> {};
template <class T, unsigned N = 0> inline constexpr size_t extent_v = extent<T, N>::value;
` + ty[i:]
	}
	if !strings.Contains(sysHeaders["type_traits"], "stddef.h") {
		editHeader("type_traits", "#define __CC_TYPE_TRAITS\n", "#define __CC_TYPE_TRAITS\n#include <stddef.h>\n")
	}
	editHeader("map", "	template <class I> void insert(I first, I last) {\n		for (; first != last; ++first)\n			insert(*first);\n	}\n	template <class KK, class... Args> pair<iterator, bool> emplace(KK &&k, Args &&...args) {", `	template <class I> void insert(I first, I last) {
		for (; first != last; ++first)
			insert(*first);
	}
	iterator insert(const_iterator, const value_type &v) { return insert(v).first; }
	iterator insert(const_iterator, value_type &&v) { return insert(static_cast<value_type &&>(v)).first; }
	template <class KK, class... Args> pair<iterator, bool> emplace(KK &&k, Args &&...args) {`)
	is := sysHeaders["istream"]
	i = strings.LastIndex(is, "}\n#endif")
	sysHeaders["istream"] = is[:i] + `template <class C, class Tr = char_traits<C>> class istreambuf_iterator {
	basic_istream<C, Tr> *__s;

public:
	typedef input_iterator_tag iterator_category;
	typedef C value_type;
	typedef ptrdiff_t difference_type;
	typedef C *pointer;
	typedef C reference;
	istreambuf_iterator() : __s(nullptr) {}
	istreambuf_iterator(basic_istream<C, Tr> &s) : __s(&s) {}
	C operator*() const { return (C)__s->peek(); }
	istreambuf_iterator &operator++() {
		__s->get();
		return *this;
	}
	bool __end() const { return !__s || __s->peek() < 0; }
	bool operator==(const istreambuf_iterator &o) const { return __end() == o.__end(); }
	bool operator!=(const istreambuf_iterator &o) const { return __end() != o.__end(); }
};
` + is[i:]
}
