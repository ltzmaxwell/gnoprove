package ticketsforeveryobjectinafunctionvalue

var total int

// @ invariant total >= 0

type T struct{ n int }

// @ requires forall p *T :: {p.n} p != nil ==> owns(p.n)
// @ requires a != nil ==> owns(a.n)
func put(a *T) {
	if a != nil {
		total = -5
	}
}

// @ ensures result >= 0
func F() int {
	f := put
	f(&T{})
	return total
}
