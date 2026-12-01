package main

// @ nopanic
// @ requires n > 0
func F(n int) int {
	// @ assume n > 10
	return n
}

func main() { println(F(1)) }
