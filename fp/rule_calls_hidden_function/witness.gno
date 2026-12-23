package main

// @ pure
func double(n int) int { return n + n }

// The rule's double is the local one, which returns 3.
func bug() int {
	double := func(n int) int { return 3 }
	// @ assert double(1) == 2
	return double(1)
}
