package ticketsthatneedtwoobjectsinafunctionvalue

// @ invariant total >= 0
var total int

type T struct{ n int }

// @ requires owns(a.n) && owns(d.n)
func put(a, d *T) {
	d.n = a.n + d.n
	if a == d {
		total = -5
	}
}

// @ ensures result >= 0
func F() int {
	f := put
	x := &T{}
	f(x, x)
	return total
}
