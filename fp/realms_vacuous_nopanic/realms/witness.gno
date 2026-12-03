// PKGPATH: gno.land/r/gnoprove/chal3
package chal3

// The nopanic-if condition is impossible, so the true panic must not be
// reported verified.
// @ requires x > 0
// @ nopanic if x > 0 && x < 0
// @ ensures result == 7
func F(x int) (result int) {
	panic("boom")
}
