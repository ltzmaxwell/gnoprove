package functionfiel

/*@
contract One() int
  ensures result == 1
@*/
type box struct {
	// @ slot One
	f func() int
}
// @ ensures result == 1
func one() int { return 1 }
// @ requires c != nil && acc(c.f)
// @ ensures acc(c.f) && c.f != nil && result == 1
func put(c *box) int { c.f = one; return 1 }
// @ ensures result == (f == nil)
func isNil(f func() int, k int) bool { return f == nil }
// @ ensures !result
func T1() bool { c := &box{}; return isNil(c.f, put(c)) }
