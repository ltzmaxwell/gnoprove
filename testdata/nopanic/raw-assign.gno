package main

// @ nopanic
func F(a, b int) int {
	c := b
	// @ raw c := 1
	return a / c
}

func main() { println(F(1, 0)) }
