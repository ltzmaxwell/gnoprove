package main

// @ requires n >= 0 && n < 1000
// @ nopanic if n >= 0
func F(n int) int {
	if n > 100 {
		panic("big")
	}
	return n
}

func main() { println(F(1)) }
