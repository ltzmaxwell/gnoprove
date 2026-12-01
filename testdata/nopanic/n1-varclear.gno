package main

var clear = func(n int) { panic("boom") }

// @ nopanic
func F() { clear(1) }

func main() { F() }
