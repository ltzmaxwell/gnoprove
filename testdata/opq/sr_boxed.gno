package sr_boxed

// A self-referring type held in a boxed struct value.
type N struct {
	next *N
	val  int
}

// @ ensures res0 == 0
func F(f func(*N)) int {
	var n N
	n.next = &N{next: &N{}}
	f(&n) // e.g. n.next.next.val = 7
	return n.next.next.val
}
