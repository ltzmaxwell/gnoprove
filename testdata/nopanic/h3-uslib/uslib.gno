package main

// @ use "my/lie"

// @ nopanic
func F() int {
	panic("boom")
}

func main() { println(F()) }
