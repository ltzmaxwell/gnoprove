package main

// @ nopanic
func F() int { return 1 }

func G() {
	// @ raw assert true
}

func main() {
	println(F())
	G()
}
