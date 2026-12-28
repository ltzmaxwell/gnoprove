package naas141

func g(n int) {
	if n == 7 {
		panic("seven")
	}
}

// @ ensures result == n
func F(n int) int {
	// @ nopanic
	g(n)
	return n
}
