package asglocal

type T struct{ X int }

// @ requires owns(*pp)
// @ ensures owns(*pp) && *pp == q && result == 2
func swap(pp **T, q *T) int { *pp = q; return 2 }

// The VM reads the pointer p before the call, so the store lands in a, not b.
// @ ensures result == 2
func Store() int {
	a, b := &T{1}, &T{5}
	p := a
	p.X = swap(&p, b)
	return b.X
}
