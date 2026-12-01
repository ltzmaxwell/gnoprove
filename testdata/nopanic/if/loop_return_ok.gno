package main

// @ requires n >= 0 && n < 100
// @ nopanic if n < 50
func F(n int) int {
	if n == 0 {
		return 0
	}
	s := 0
	// @ invariant 0 <= i && i <= n
	// @ decreases n - i
	for i := 0; i < n; i++ {
		if i >= 50 {
			panic("big")
		}
		s++
	}
	return s
}

func main() { println(F(3)) }
