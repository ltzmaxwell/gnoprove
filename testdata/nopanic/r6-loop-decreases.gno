package main

// @ requires n >= 0
// @ nopanic
func R6Loop(n int) int {
	x := 0
	// @ invariant 0 <= i && i <= n
	// @ decreases n - i
	for i := 0; i < n; i++ {
		x++
	}
	return x
}

func main() { println(R6Loop(3)) }
