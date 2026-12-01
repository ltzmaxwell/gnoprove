package main

// @ nopanic if n > 9223372036854775807
func F(n int) int {
	return 100 / n
}

func main() { println(F(1)) }
