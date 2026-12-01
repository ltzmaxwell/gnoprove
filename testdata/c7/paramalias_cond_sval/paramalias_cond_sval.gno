package paramalias_cond_sval

type A struct{ n int }
type S struct{ p, q *A }

// Bump(true, S{x, x}) returns 0.
// @ requires b ==> owns(s.p.n) && owns(s.q.n)
// @ ensures b ==> res0 == 7
func Bump(b bool, s S) int {
	if b {
		s.p.n = 7
		s.q.n = 0
		return s.p.n
	}
	return 0
}
