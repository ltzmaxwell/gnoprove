package paramalias_cond_eqfalse

type A struct{ n int }

// Bump(x, x) returns 0: the guard (p != q) == false is p == q.
// @ requires (p != q) == false ==> owns(p.n) && owns(q.n)
// @ ensures p == q ==> res0 == 7
func Bump(p, q *A) int {
	if p == q {
		p.n = 7
		q.n = 0
		return p.n
	}
	return 0
}
