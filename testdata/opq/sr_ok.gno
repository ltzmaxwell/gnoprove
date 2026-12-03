package sr_ok

// An honest twin of the list shape: the type-wide forget fires, then the
// body re-establishes the fact it claims.
type N struct {
	next *N
	val  int
}

// @ ensures res0 == 7
func F(f func(*N)) int {
	n := &N{next: &N{}}
	n.next.val = 7
	f(n) // forgets every N field on every object, n's included
	n.next = &N{val: 7}
	return n.next.val
}
