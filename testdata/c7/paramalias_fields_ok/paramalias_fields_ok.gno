package paramalias_fields_ok

type A struct{ n, m int }

// Different fields: Bump(x, x) returns 7.
// @ requires owns(p.n) && owns(q.m)
// @ ensures res0 == 7
func bump(p, q *A) int {
	if p == nil || q == nil {
		panic("nil")
	}
	p.n = 7
	q.m = 0
	return p.n
}

// Hook makes bump an entry without the exported-name premises.
func Hook() func(p, q *A) int { return bump }
