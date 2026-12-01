package main

// @ requires x >= -9007199254740992 && x <= 9007199254740992
func F(x int) int {
	y := int(float64(x))
	// @ assert y == x
	return y
}

func main() { F(1) }
