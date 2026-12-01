package main

// @ nopanic
func F(x int) int {
	// @ raw assert x == 1 goto L
	return x
}

func main() { println(F(1)) }
