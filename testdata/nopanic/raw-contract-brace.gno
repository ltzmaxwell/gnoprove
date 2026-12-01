package main

// @ nopanic
// @ raw requires true { if (false)
func F() int {
	panic("boom")
	// @ raw label L }
}

func main() { println(F()) }
