package aiapf140

// @ pure
func P(n int) int {
	// @ assert n == 5
	return n
}

// @ ensures result == P(7)
func F() int { return 7 }
