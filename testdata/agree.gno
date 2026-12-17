package avl

// Every function here returns an expression and promises, in a contract,
// that its result IS that expression. The two sides go through different
// translators -- the code one and the ghost one -- so if they encode the
// same Gno differently, the generated `ensures` and the generated body
// disagree textually. check-agree.sh compares them.

type Pt struct{ n int }

type Holder struct {
	byValue Pt
	byRef   Pt
}

// @ requires acc(p.n)
// @ ensures  acc(p.n)
func (p *Pt) touch() {
	p.n = p.n
}

// Calling a pointer-receiver method on the field takes its address, which
// is what makes byRef a heap object rather than a value.
// @ requires acc(h.byRef) && acc(h.byRef.n)
// @ ensures  acc(h.byRef) && acc(h.byRef.n)
func bump(h *Holder) {
	h.byRef.touch()
}

// @ requires acc(p.n, 1/2)
// @ ensures  acc(p.n, 1/2) && res0 == p.n
func heapField(p *Pt) int { return p.n }

// @ ensures res0 == v.n
func valueField(v Pt) int { return v.n }

// @ requires acc(h.byValue, 1/2)
// @ ensures  acc(h.byValue, 1/2) && res0 == h.byValue.n
func nestedValue(h *Holder) int { return h.byValue.n }

// @ requires acc(h.byRef, 1/2) && acc(h.byRef.n, 1/2)
// @ ensures  acc(h.byRef, 1/2) && acc(h.byRef.n, 1/2) && res0 == h.byRef.n
func nestedRef(h *Holder) int { return h.byRef.n }

// @ requires acc(s) && len(s) > 0 && acc(s[0])
// @ ensures  acc(s) && len(s) > 0 && acc(s[0]) && res0 == s[0]
func sliceElem(s []int) int { return s[0] }

// @ requires acc(s)
// @ ensures  acc(s) && res0 == len(s)
func sliceLen(s []int) int { return len(s) }

// @ ensures res0 == a[1]
func arrayElem(a [3]int) int { return a[1] }

// @ ensures res0 == len(str)
func strLen(str string) int { return len(str) }

// @ requires acc(*q)
// @ ensures  acc(*q) && res0 == *q
func deref(q *int) int { return *q }

// Gno's / and % truncate toward zero; Viper's own operators do not. Both
// translators must reach for the same correction.
// @ requires b != 0
// @ requires a != -9223372036854775808 || b != -1
// @ ensures  res0 == a / b
func quo(a int, b int) int { return a / b }

// @ requires b != 0
// @ ensures  res0 == a % b
func rem(a int, b int) int { return a % b }

// A field whose address is taken lives in a cell, so reading it is two
// steps rather than one. Both translators have to take the same two.
type Box struct{ n int }

// @ requires acc(b.n)
// @ ensures  acc(b.n) && res0 == b.n
func boxedField(b *Box) int { return b.n }

// @ requires acc(b.n) && acc(p)
// @ ensures  acc(b.n) && acc(p) && res0 == *p
func throughPointer(b *Box, p *int) int {
	q := &b.n
	_ = q
	return *p
}

// A float is uninterpreted: both translators must reach for the same
// domain function, or a specification would be about different arithmetic
// from the code it constrains. IEEE-754 equality is irreflexive on NaN, so
// the postcondition holds when the result is non-NaN.
// @ requires (a + b) == (a + b)
// @ ensures res0 == a + b
func fadd(a float64, b float64) float64 { return a + b }

// @ requires (a * b) == (a * b)
// @ ensures res0 == a * b
func fmul(a float64, b float64) float64 { return a * b }

// Compound and plain concatenation must reach the same operator.
// @ ensures res0 == a + b
func catPlain(a string, b string) string { return a + b }

// A map read that misses is Gno's zero value, not Viper's error, so both
// translators have to reach for the same test-and-default -- the shape
// `has` is built from too.
// @ requires acc(m)
// @ ensures  acc(m) && res0 == m[k]
func mapRead(m map[string]int, k string) int { return m[k] }

// A promoted method belongs to the type that declares it, and its receiver
// is the embedded field. Both translators have to walk down to that field,
// or the contract constrains a different object from the body.
type inner struct{ k int }

// @ pure
// @ ensures res0 == i.k
func (i inner) Val() int { return i.k }

type outerV struct{ inner }

// @ ensures res0 == o.Val()
func promotedByValue(o outerV) int { return o.Val() }

type outerP struct{ inner }

// Through a pointer the embedded value is a heap field, so reading it in
// the contract needs the permission the body needs.
// @ requires acc(o.inner)
// @ ensures  acc(o.inner)
// @ ensures  res0 == o.Val()
func promotedByPointer(o *outerP) int { return o.Val() }

// A promoted field is read out of the embedded struct that declares it.
// The embedded value sits inside its outer struct, so both translators have
// to walk through it the same way.
type embInner struct{ k int }

type embOuterV struct {
	embInner
	other int
}

// @ ensures res0 == o.k
func promotedFieldByValue(o embOuterV) int { return o.k }

type embOuterP struct {
	embInner
	other int
}

// @ requires acc(o.embInner)
// @ ensures  acc(o.embInner) && res0 == o.k
func promotedFieldByPointer(o *embOuterP) int { return o.k }

// A chained call. The specification side has to work out what the inner
// call returns before it can name the outer call's receiver, and both
// sides have to reach the same two functions in the same order.
// @ use "std/realm"
// @ ensures res0 == rlm.Previous().Address()
func frameCaller(rlm realm) address { return rlm.Previous().Address() }
