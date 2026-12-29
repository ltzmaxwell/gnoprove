package decimalbesideafloat32

// @ ensures result == (x == 0.1)
func F(x float32) bool {
	return float64(x) == 0.1
}
