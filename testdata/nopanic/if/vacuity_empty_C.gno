package main

// @ requires n >= -1000 && n < 1000
// @ nopanic if n > 0 && n < 0
func F(n int) int {
	return 100 / n
}

func main() { println(F(1)) }
