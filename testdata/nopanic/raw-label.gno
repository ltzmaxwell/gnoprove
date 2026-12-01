package main

// @ nopanic
func F() int {
	// @ raw label L
	// @ raw assert old[L](true)
	return 1
}

func main() { println(F()) }
