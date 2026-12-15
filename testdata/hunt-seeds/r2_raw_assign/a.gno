package a

// @ ensures result == 1
func F(x int) int {
	y := x
	// @ raw y := 1
	return y
}
