package paramalias_cond_ok

type A struct{ n int }

// The guard states p != q, so an aliased caller is owed only p.n: no premise.
// @ requires owns(p.n) && (p != q ==> owns(q.n))
// @ ensures res0 == 7
func Bump(p, q *A) int {
	if p != q {
		q.n = 0
	}
	p.n = 7
	return p.n
}
