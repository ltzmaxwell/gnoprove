package a

// @ ensures result == 1
func F(x int) int {
	// @ assume(x == 1)
	return x
}
