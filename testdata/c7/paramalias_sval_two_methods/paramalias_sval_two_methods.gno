package paramalias_sval_two_methods

type T struct{ n int }

type S struct{ a, b *T }

// @ requires owns(s.a.n) && owns(s.b.n)
// @ ensures result == 1
func (s S) F2() int {
	s.a.n = 1
	s.b.n = 2
	return s.a.n
}

// @ requires owns(s.a.n) && owns(s.b.n)
// @ ensures result == 1
func (s S) F() int {
	s.a.n = 1
	s.b.n = 2
	return s.a.n
}
