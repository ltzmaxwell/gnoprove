package paramalias_pq

type A struct{ n int }

// Bump(x, x) returns 0; the premise p != q is printed (D5).
// @ requires owns(p.n) && owns(q.n)
// @ ensures res0 == 7
func Bump(p, q *A) int {
	p.n = 7
	q.n = 0
	return p.n
}
