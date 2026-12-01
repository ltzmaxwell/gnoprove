package main

var limit int

func SetLimit(x int) { limit = x }

// @ requires n >= 0 && n < 1000
// @ nopanic if limit > 0
func F(n int) int {
	return n / 2
}

func main() {
	SetLimit(1)
	println(F(3))
}
