package main

// @ nopanic
func F(n int) int { return G(n) }

func G(n int) int { return n + 1 }

func main() { println(F(1)) }
