package wholeconstantinafloat32

// F compares two numbers that Go rounds to the same float32.
// @ ensures result
func F() bool {
	var f float32 = 1<<60 + 1<<36 + 1
	var g float32 = 1<<60 + 1<<37
	return int(f) == int(g)
}
