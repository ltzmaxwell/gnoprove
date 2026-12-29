package receivercall

type N int
// @ ensures result == (n == nil)
func (n *N) Nil() bool { return n == nil }
type S struct{ n N }
type C struct{ n int }
// @ requires c != nil && acc(c.n) && c.n >= 0 && c.n < 100
// @ ensures acc(c.n) && c.n == old(c.n) + 1 && result != nil && acc(result.n)
func mk(c *C) *S { c.n++; return &S{} }
// @ ensures result == 2
func T1() int {
	c := &C{}
	if mk(c).n.Nil() { return 7 }
	return c.n
}
