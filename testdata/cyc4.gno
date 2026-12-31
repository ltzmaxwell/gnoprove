package f

type T struct {
	L *T
	V int
}
type Box struct{ CB func(*T) }

// @ requires acc(t.L, 1/4) && acc(t.L.L, 1/4) && acc(t.L.L.L, 1/4) && acc(t.L.L.L.L, 1/4) && acc(t.L.L.L.L.V)
// @ ensures acc(t.L, 1/4) && acc(t.L.L, 1/4) && acc(t.L.L.L, 1/4) && acc(t.L.L.L.L, 1/4) && acc(t.L.L.L.L.V)
func evil(t *T) { t.L.L.L.L.V = 99 }

// W holds n4 directly; the handler reaches it four L hops down a cyclic type.
// @ ensures result == 1
func W(b *Box) int {
	n4 := &T{V: 1}
	n3 := &T{L: n4}
	n2 := &T{L: n3}
	n1 := &T{L: n2}
	t := &T{L: n1}
	b.CB = evil
	b.CB(t)
	return n4.V
}
