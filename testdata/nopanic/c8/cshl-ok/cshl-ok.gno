package main

// @ nopanic
// @ requires n >= 0
func F(a int, n int) int {
	a <<= n
	return a
}

func main() { println(F(1, 2)) }
