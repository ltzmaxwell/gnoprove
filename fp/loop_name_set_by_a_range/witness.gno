// PKGPATH: gno.land/r/loopnameset
package loopnameset

// @ ensures result == 0
func F() int {
	a := [2]int{4, 7}
	x := 0
	for x := 0; x < 1; x++ {
		for x = range a {
		}
	}
	return x
}
