package main

// @ requires n >= 0 && n < 10
// @ nopanic if n > 5
func F(n int, a any) int {
	if n < 3 {
		return a.(int)
	}
	return n
}

func main() { println(F(7, 1)) }
