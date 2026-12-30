package contractlostfromaslot

/*@
contract Check(x int) bool
  requires x >= 0
@*/

type box struct {
	// @ slot Check
	f func(x int) bool
}

// @ invariant total >= 0
var total int

// @ ensures result >= 0
func F() int {
	s := &box{}
	s.f = func(x int) bool { total = x; return true }
	g := s.f
	g(-5)
	return total
}
