package main

// @ pure
func npif_G(n int) bool { return n < 0 && n > 0 }

// @ requires n > 5 && n < 1000
// @ nopanic
func G(n int) int {
	return 100 / n
}

// @ requires b >= 0 && b < 1000
// @ nopanic if b != 0
func H(a, b int) int {
	return a / b
}

func main() { println(G(6), H(1, 1), npif_G(1)) }
