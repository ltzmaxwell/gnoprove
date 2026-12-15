package a

// @ ensures result == 1
func F(x int) int {
	// @ raw assume(x == 1)
	return x
}
