package shiftassignmentbyanarrowcount

// @ ensures result == result2
func L(n int) (int, int) {
	c := uint8(n)
	a := 1
	a <<= c
	return a, 1 << c
}

// @ ensures result == result2
func R(n int) (int, int) {
	c := uint8(n)
	a := 8
	a >>= c
	return a, 8 >> c
}
