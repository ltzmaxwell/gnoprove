package mapfield

type M map[string]int

// @ ensures result == (l == nil)
func (l *M) IsNil() bool { return l == nil }

type S struct{ m M }

// @ ensures result
func T() bool {
	s := &S{}
	return s.m.IsNil()
}
