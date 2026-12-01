package vac2

// The invariant holds on entry and is preserved, but together with the
// loop's exit it is contradictory, so nothing reaches the return. The
// contract is satisfiable, so only the body probe can tell.
// @ requires n > 0
// @ ensures  res0 == 99
func deadLoop(n int) int {
	i := 0
	// @ invariant i == 0
	for i < n {
	}
	return 99
}

// @ ensures res0 == 1
func fine() int { return 1 }
