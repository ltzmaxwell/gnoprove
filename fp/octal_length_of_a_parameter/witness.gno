package octallengthofaparameter

// @ ensures result == 10
func F(a [010]int) int {
	n := 0
	// @ invariant n == i_range && n <= 10
	for range a {
		n++
	}
	return n
}

// @ ensures result == 10
func H(a [010]int) int { return len(a) }
