package main

// @ nopanic if a >= 0 && a < 100
func F(a int) int {
	if a == 9223372036854775807 {
		panic("max")
	}
	return 0
}
