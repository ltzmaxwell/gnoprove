// PKGPATH: gno.land/r/looprulekey
package looprulekey

// F counts the rounds that begin with the rule broken.
// @ requires readsAll(l)
func F(l []int) int {
	broken := 0
	for i := 0; i < 7; i++ {
		broken = 0
	}
	// @ invariant i >= 7
	for i := range l {
		if i < 7 {
			broken++
			i = 7
		}
	}
	return broken
}
