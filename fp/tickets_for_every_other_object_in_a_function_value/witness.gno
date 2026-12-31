package ticketsforeveryotherobjectinafunctionvalue

var total int

// @ invariant total >= 0

type T struct{ n int }

// @ requires forall p *T :: {p.n} p != nil && p != a ==> owns(p.n)
// @ requires owns(b.n)
func put(a, b *T) {
	b.n = 1
	if a != b {
		total = -5
	}
}

// @ ensures result >= 0
func F() int {
	f := put
	f(&T{}, &T{})
	return total
}
