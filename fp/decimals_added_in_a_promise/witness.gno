package decimalsaddedinapromise

// @ ensures result == (x == 0.1 + 0.2)
func F(x float64) bool {
	a, b := 0.1, 0.2
	return x == a+b
}
