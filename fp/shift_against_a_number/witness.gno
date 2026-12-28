package saan156

// @ ensures result
func Same(n int) bool {
	x := 1 << n
	return (1<<n > 0) == (x > 0)
}
