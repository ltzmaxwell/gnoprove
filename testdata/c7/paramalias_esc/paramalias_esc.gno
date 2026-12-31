package paramalias_esc

type A struct{ n int }

// Hook()(x, x) returns 0: bump escapes, so it is an entry.
// @ requires owns(p.n) && owns(q.n)
// @ ensures res0 == 7
func bump(p, q *A) int {
	if p == nil || q == nil {
		panic("nil")
	}
	p.n = 7
	q.n = 0
	return p.n
}

func Hook() func(p, q *A) int { return bump }
