package smelem

type N int

// @ requires s != nil
func (s *N) Set() { *s = 9 }

// @ ensures result == 3
func P() int {
	xs := [2]N{3, 5}
	f := xs[1].Set
	xs[1] = 3
	f()
	return int(xs[1])
}
