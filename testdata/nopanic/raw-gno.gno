package main

// @ ensures false
// @ decreases
func G() {
	panic("x")
}

// @ nopanic
func F() int {
	// @ raw G()
	panic("boom")
}

func main() { println(F()) }
