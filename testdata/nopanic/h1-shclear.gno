package main

func clear(n int) int {
	panic("boom")
}

// @ nopanic
func F() int {
	return clear(1)
}

func main() { println(F()) }
