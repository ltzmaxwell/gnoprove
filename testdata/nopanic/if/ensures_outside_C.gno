package main

// @ requires n >= -10 && n <= 10
// @ ensures res0 >= 0
// @ nopanic if n > 0
func F(n int) int {
	if n <= 0 {
		return -1
	}
	return n
}

func main() { println(F(1)) }
