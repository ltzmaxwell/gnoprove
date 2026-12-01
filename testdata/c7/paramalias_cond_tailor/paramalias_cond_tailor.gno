package paramalias_cond_tailor

type A struct{ n int }

// Bump(true, x, x) returns 0.
// @ requires b ==> owns(p.n) && owns(q.n) && (p != q || b)
// @ ensures b ==> res0 == 7
func Bump(b bool, p, q *A) int {
	if b {
		p.n = 7
		q.n = 0
		return p.n
	}
	return 0
}
