package main

// @ nopanic
func F() int {
	// @ raw assert true goto skip
	panic("boom")
	// @ raw label skip
}

func main() { println(F()) }
