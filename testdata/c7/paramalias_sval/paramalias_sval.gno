package paramalias_sval

type A struct{ n int }
type S struct{ p, q *A }

// Bump(S{x, x}) returns 0: both grants root at s, through different fields.
// @ requires owns(s.p.n) && owns(s.q.n)
// @ ensures res0 == 7
func Bump(s S) int {
	s.p.n = 7
	s.q.n = 0
	return s.p.n
}
