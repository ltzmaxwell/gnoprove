package discard_div

// F(0) panics on the VM although nothing reads the quotient.
// @ ensures result == 1
func F(n int) int {
	_ = 4 / n
	return 1
}
