package main

// @ nopanic
func F() int {
	// @ raw assert true } {
	return 1
}

func main() { println(F()) }
