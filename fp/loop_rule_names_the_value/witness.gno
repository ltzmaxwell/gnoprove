// PKGPATH: gno.land/r/looprulevalue
package looprulevalue

// F counts the rounds that begin with the rule broken.
// @ preserves readsAll(l)
func F(l []int) int {
	n, broken := 0, 0
	// @ invariant n == 0 || x == n
	for _, x := range l {
		if n != 0 && x != n {
			broken++
		}
		n = x
	}
	return broken
}
