package smhand

type N int

// @ requires s != nil
func (s *N) Set() { *s = 9 }

type B struct{ V N }

func call(f func()) { f() }

// @ ensures result == 6
func P() int {
	b := B{V: 6}
	call(b.V.Set)
	return int(b.V)
}
