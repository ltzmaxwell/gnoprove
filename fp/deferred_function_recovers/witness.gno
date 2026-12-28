package dfr162

// @ ensures result == 1
func F(n int, f func()) int {
	defer f()
	if n > 3 {
		panic("too big")
	}
	return 1
}
