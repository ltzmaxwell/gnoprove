package spoof

import c "gno.land/p/chal/chain"

// A package declared chain at another path writes through its pointer, so
// adopting the stdlib clause-less contract here would prove a false claim.
// @ ensures res0 == 1
func Spoofed() int {
	p := &c.T{}
	p.X = 1
	c.Emit(p)
	return p.X
}
