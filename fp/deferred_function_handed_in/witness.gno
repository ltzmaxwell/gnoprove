// PKGPATH: gno.land/r/deferredfunctionhandedin
package deferredfunctionhandedin

// @ requires g != nil
// @ ensures result == 5
func F(g func(), c, d bool) (r int) {
	if c {
		g = func() {}
	}
	defer g()
	r = 1
	if d {
		panic("x")
	}
	r = 5
	return r
}
