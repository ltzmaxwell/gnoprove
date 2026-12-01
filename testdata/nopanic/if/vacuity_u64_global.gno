package main

var d uint64 = 1

// @ nopanic if d > 18446744073709551615
func F(a int) int {
	return a / 2
}

func main() { println(F(1)) }
