package main

// @ requires n >= 0 && n < 100
// @ decreases n
// @ nopanic if n != 7
func F(n int) int {
	if n == 7 {
		panic("seven")
	}
	if n == 0 {
		return 0
	}
	return F(n - 1)
}

func main() { println(F(3)) }
