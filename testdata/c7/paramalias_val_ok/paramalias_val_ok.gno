package paramalias_val_ok

type A struct{ n int }

// u and v are copies, not heap cells: Bump(x, *x, *x) returns 7.
// @ requires owns(p.n)
// @ ensures res0 == 7
func bump(p *A, u, v A) int {
	u.n = 0
	v.n = 1
	p.n = 7
	return p.n + u.n - u.n
}

// Hook makes bump an entry without the exported-name premises.
func Hook() func(p *A, u, v A) int { return bump }
