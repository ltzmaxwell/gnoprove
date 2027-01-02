// PKGPATH: gno.land/r/loopnamestart
package loopnamestart

// @ ensures result == 5
func F() int {
	for x := 0; x < 1; x++ {
		x := 5
		// @ invariant x == 5
		for x := x; x < 9; x++ {
			return x
		}
	}
	return 5
}
