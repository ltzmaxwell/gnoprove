package paramalias_bodiless_ok

type A struct{ n int }

/*@
predicate P(a *A)
@*/

// P has no body: it holds no field, so nothing it grants meets q.n.
// @ requires owns(P(p)) && owns(q.n)
// @ ensures res0 == 7
func bump(p, q *A) int {
	q.n = 7
	return q.n
}

// Hook makes bump an entry without the exported-name premises.
func Hook() func(p, q *A) int { return bump }
