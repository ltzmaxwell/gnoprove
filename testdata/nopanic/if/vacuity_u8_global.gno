package main

var d uint8 = 1

// @ nopanic if d > 255
func F(a int) int {
	return a / 2
}

func main() { println(F(1)) }
