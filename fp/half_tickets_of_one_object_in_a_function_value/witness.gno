package halfticketsofoneobjectinafunctionvalue

// @ invariant total >= 0
var total int

type T struct{ n int }

// @ requires reads(a.n) && reads(b.n) && reads(c.n) && owns(d.n)
func put(a, b, c, d *T) {
	d.n = a.n + b.n + c.n + d.n
	if a == b && b == c {
		total = -5
	}
}

// @ ensures result >= 0
func F() int {
	f := put
	x := &T{}
	f(x, x, x, &T{})
	return total
}
