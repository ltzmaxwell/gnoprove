package main

// @ nopanic
// @ requires false
func F() int {
	panic("boom")
}

func main() { println(F()) }
