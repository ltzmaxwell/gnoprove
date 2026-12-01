package main

// @ nopanic
func F() int {
	// @ raw while (true) {}
	panic("boom")
}

func main() { println(F()) }
