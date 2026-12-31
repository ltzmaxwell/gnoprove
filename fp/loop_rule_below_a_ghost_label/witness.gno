// PKGPATH: gno.land/r/demo/looprulebelowaghostlabel
package looprulebelowaghostlabel

// @ ensures result == x
func F(x int) int {
	// @ label L
	// @ invariant x == 1
	return x
}
