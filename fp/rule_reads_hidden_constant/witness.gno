package main

const last = 7

// The rule reads the constant instead of the loop variable.
func bug() (n int) {
	// @ invariant 0 <= last && last <= 9
	for last := 0; last < 3; last++ {
		// @ assert last == 7
		n = n*10 + last
	}
	return n
}
