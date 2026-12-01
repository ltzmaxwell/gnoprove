package main

var max = func(a, b int) int {
	panic("boom")
}

// @ nopanic
func F() int { return max(1, 2) }

func main() { println(F()) }
