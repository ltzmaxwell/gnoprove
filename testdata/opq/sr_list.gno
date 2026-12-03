package sr_list

// A self-referring own struct: an opaque call may write its deep cells.
type N struct {
	next *N
	val  int
}

// @ ensures res0 == 0
func F(f func(*N)) int {
	n := &N{next: &N{next: &N{}}}
	f(n) // e.g. n.next.next.val = 7
	return n.next.next.val
}
