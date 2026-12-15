// PKGPATH: gno.land/r/chalb/b
package b

// @ ensures res0 == x
func Good(x int) int {
	return x
}

// @ ensures res0 == x+1
func Bad(x int) int {
	return x
}
