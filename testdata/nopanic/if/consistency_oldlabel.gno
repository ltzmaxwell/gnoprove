package main

// @ requires a >= 0 && a < 1000
// @ requires b >= 0 && b < 1000
// @ ensures b != 0 ==> res0 == a / b
// @ nopanic if b != 0
func F(a, b int) int {
	return a / b
}

func G(x int) int {
	// @ assert old[Nowhere](x) == x
	return 0
}

func main() { println(F(1, 1), G(1)) }
