package paramalias_cond_esc

type A struct{ n int }

// Hook()(true, x, x) returns 0: bump escapes, so it is an entry.
// @ requires b ==> owns(p.n) && owns(q.n)
// @ ensures b ==> res0 == 7
func bump(b bool, p, q *A) int {
	if b && (p == nil || q == nil) {
		panic("nil")
	}
	if b {
		p.n = 7
		q.n = 0
		return p.n
	}
	return 0
}

func Hook() func(b bool, p, q *A) int { return bump }
