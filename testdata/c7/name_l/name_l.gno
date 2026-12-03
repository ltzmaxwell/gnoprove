package name_l

// The assigned parameter x gets a copy; a local x_l must not be that copy.
// @ ensures result == 2
func F(x int) int {
	x = 1
	x_l := 2
	_ = x_l
	return x
}
