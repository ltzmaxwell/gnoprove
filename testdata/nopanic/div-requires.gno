package main

// @ nopanic
// @ requires b != 0
func F(a, b int) int { return a / b }

func main() { println(F(4, 2)) }
