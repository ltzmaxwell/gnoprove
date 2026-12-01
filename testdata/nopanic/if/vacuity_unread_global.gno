package main

var d int = 1

// @ pure
func big() bool { return d > 9223372036854775807 }

// @ nopanic if big()
func F(a int) int {
	return a / 2
}

func main() { println(F(1)) }
