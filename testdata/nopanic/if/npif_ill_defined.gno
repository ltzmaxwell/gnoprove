package main

// @ pure
// @ requires x > 0
func pos(x int) bool { return x > 0 }

// @ requires n >= 0 && n < 10
// @ nopanic if pos(n)
func F(n int) int { return n }

func main() { println(F(1)) }
