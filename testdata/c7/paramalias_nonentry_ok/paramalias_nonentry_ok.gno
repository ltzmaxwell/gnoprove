package paramalias_nonentry_ok

type A struct{ n int }

// Not an entry: every caller exhales both grants, so bump(x, x) cannot be called.
// @ requires owns(p.n) && owns(q.n)
// @ ensures owns(p.n) && owns(q.n) && res0 == 7
func bump(p, q *A) int {
	p.n = 7
	q.n = 0
	return p.n
}

// @ ensures res0 == 7
func Run() int {
	return bump(&A{}, &A{})
}
