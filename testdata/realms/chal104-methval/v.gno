// PKGPATH: gno.land/r/gnoprove/realms/c104methvalv

// Entry hands C1 a bound method value over a local; C1 runs it.
package c104methvalv

import "gno.land/r/gnoprove/realms/c104methvalc1"

type ctr struct {
	n int
}

// @ requires acc(c.n)
// @ ensures acc(c.n)
func (c *ctr) inc() {
	c.n = 5
}

// @ ensures res0 == 1
func Entry() int {
	var c ctr
	c.n = 1
	c104methvalc1.Take(c.inc)
	return c.n
}
