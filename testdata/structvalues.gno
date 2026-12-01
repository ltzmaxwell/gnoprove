package demo

// A struct used by value is copied on assignment and on every call, so it is
// modelled as an ADT rather than as a heap object.

type Coin struct {
	denom  string
	amount int
}

// @ requires -9223372036854775808 <= c.amount + n && c.amount + n <= 9223372036854775807
// @ ensures res.denom == c.denom
// @ ensures res.amount == c.amount + n
func add(c Coin, n int) (res Coin) {
	c.amount = c.amount + n
	return c
}

// @ ensures res == c.amount
func amountOf(c Coin) (res int) {
	return c.amount
}

// The caller's coin is unchanged: add received a copy.
// @ requires c.amount <= 9223372036854775807 - 10
// @ ensures res == c.amount
func addThenRead(c Coin) (res int) {
	other := add(c, 10)
	_ = other
	return c.amount
}

// @ ensures res.denom == d && res.amount == 0
func newCoin(d string) (res Coin) {
	return Coin{denom: d}
}

// A declared variable is zeroed in Go, and a field of a field is still a
// value: setting one rebuilds every value on the way out, because each is
// read with a destructor and so cannot be assigned to.
type Inner struct {
	n    int
	flag bool
}

type Outer struct {
	in  Inner
	tag string
}

// @ ensures res0 == 5
func setNested() int {
	var o Outer
	o.in.n = 5
	return o.in.n
}

// @ ensures res0
func zeroed() bool {
	var o Outer
	o.in.flag = !o.in.flag
	return o.in.flag
}

// The outer value is a copy, so the inner one is too.
// @ ensures res0 == 1
func nestedCopy() int {
	var a Outer
	a.in.n = 1
	b := a
	b.in.n = 2
	_ = b
	return a.in.n
}
