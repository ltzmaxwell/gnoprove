package sr_slice

// A self-referring type through a slice field.
type N struct {
	kids []*N
	val  int
}

// @ ensures res0 == 0
func F(f func(*N)) int {
	n3 := &N{}
	n2 := &N{kids: []*N{n3}}
	n := &N{kids: []*N{n2}}
	f(n) // e.g. n.kids[0].kids[0].val = 7
	return n.kids[0].kids[0].val
}
