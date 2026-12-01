package resultalias

// `result` in a method's contract is its one result, named or not, as it
// is in a pure function.

type Counter struct {
	n int
}

// @ requires a < 9223372036854775807
// @ ensures result == a + 1
func inc(a int) int {
	b := a + 1
	return b
}

// @ requires acc(c.n) && c.n < 9223372036854775807
// @ ensures acc(c.n) && c.n == old(c.n) + 1 && result == c.n
func (c *Counter) Bump() int {
	c.n = c.n + 1
	return c.n
}

// @ requires -4611686018427387904 <= a && a <= 4611686018427387903
// @ ensures result == a * 2 && doubled == result
func double(a int) (doubled int) {
	return a * 2
}
