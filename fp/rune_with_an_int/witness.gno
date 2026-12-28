package rwai148

// @ ensures result == 1210065408
func F() int {
	x := 'a' + 1
	x = x * 100000000
	return int(x)
}
