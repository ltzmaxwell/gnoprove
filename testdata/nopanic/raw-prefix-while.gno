package main

// @ nopanic
func F() int {
	// @ raw exhale true while (true) {}
	panic("boom")
}

func main() { println(F()) }
