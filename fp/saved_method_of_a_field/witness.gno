package smfield

type N int

// @ requires s != nil
func (s *N) Set() { *s = 9 }

type B struct{ V N }

// @ ensures result == 6
func P() int {
	b := B{V: 3}
	f := b.V.Set
	b.V = 6
	f()
	return int(b.V)
}
