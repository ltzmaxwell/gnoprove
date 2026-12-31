// PKGPATH: gno.land/r/demo/contractlostbyastructconversion
package contractlostbyastructconversion

/*@
contract Check(x int) bool
  requires x >= 0
@*/

type box struct {
	// @ slot Check
	f func(x int) bool
}

type raw struct{ f func(x int) bool }

// @ invariant total >= 0
var total int

// @ ensures result >= 0
func F(cur realm) int {
	s := &box{}
	s.f = func(x int) bool { total = x; return true }
	r := raw(*s)
	r.f(-5)
	return total
}
