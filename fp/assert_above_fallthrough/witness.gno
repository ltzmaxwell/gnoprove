package aaf140

// @ ensures result == n
func F(n int) int {
	switch n {
	case 7:
		// @ assert n == 5
		fallthrough
	case 8:
	}
	return n
}
