package paramalias_sval_four

type T struct{ n int }

type S struct{ a, b, c, d *T }

// @ requires reads(s.a.n) && reads(s.b.n) && reads(s.c.n) && reads(s.d.n)
// @ ensures result == 1
func (s S) F() int {
	x := s.a.n + s.b.n + s.c.n + s.d.n
	if s.a == s.b && s.b == s.c {
		return 2 + 0*x
	}
	return 1
}
