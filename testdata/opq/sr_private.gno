package sr_private

// An honest twin: the self-referring local is private, so no opaque call
// forgets it and its facts stay.
type N struct {
	next *N
	val  int
}

// @ ensures res0 == 0
func F() int {
	n := &N{next: &N{next: &N{}}}
	return n.next.next.val
}
