// PKGPATH: gno.land/r/loopnamerange
package loopnamerange

// @ preserves readsAll(l) && len(l) == 2
// @ ensures result == 1
func F(l []int, x int) int {
	// @ invariant readsAll(l) && len(l) == 2
	// @ invariant x == 0
	for x := 0; x < 1; x++ {
		// @ invariant x == 0
		for x := range l[x:] {
			return x + 1
		}
	}
	return 0
}
