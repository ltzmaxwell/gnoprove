package main

// @ nopanic
func F(a int) int {
	a++
	return a
}

func main() { println(F(1)) }
