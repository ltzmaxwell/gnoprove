package main

func F(x int) int {
	y := int(float64(x))
	// @ assert y == x
	return y
}

func main() { F(1) }
