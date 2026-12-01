package main

// @ requires n >= 0 && n < 10
// @ nopanic if n < 5
func F(n int) int {
	n = 100
	if n >= 5 {
		panic("big")
	}
	return n
}

func main() { println(F(1)) }
