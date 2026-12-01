package main

var d int = 1

// @ nopanic if d > 9223372036854775807
func F(a int) int {
	return a / d
}

func main() { println(F(1)) }
