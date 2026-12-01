package main

// @ nopanic
func F(g func(int) int, n int) int { return g(n) }

func main() { println(F(func(i int) int { return i }, 1)) }
