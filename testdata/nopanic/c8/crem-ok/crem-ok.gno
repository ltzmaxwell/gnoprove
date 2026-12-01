package main

// @ nopanic
// @ requires b != 0
func F(a int, b int) int {
	a %= b
	return a
}

func main() { println(F(4, 2)) }
