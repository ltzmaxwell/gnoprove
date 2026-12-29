package decimalsmultipliedinapromise

// @ ensures result == (x < 3 * 0.1)
func F(x float64) bool {
	a, b := 3.0, 0.1
	return x < a*b
}
