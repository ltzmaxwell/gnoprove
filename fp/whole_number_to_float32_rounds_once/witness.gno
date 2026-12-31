package wholenumbertofloat32roundsonce

// F says that n goes to a float32 the same way directly and through a float64.
// @ ensures result
func F(n int) bool {
	return int(float32(n)) == int(float32(float64(n)))
}
