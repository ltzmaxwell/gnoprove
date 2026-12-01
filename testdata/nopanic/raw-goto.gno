package main

// @ nopanic
func F() int {
	// @ raw goto skip
	panic("boom")
	// @ label skip
}

func main() { println(F()) }
