package functioninal

/*@
contract One() int
  ensures result == 1
@*/
type box struct {
	// @ slot One
	f func() int
}
type two struct {
	// @ slot One
	f func() int
	n int
}
// @ ensures result == 1
func one() int { return 1 }
// @ requires c != nil && acc(c.f)
// @ ensures acc(c.f) && c.f != nil && result == 1
func put(c *box) int { c.f = one; return 1 }
// @ ensures !result
func T1() bool {
	c := &box{}
	t := two{c.f, put(c)}
	return t.f == nil
}
