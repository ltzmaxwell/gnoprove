package main

// @ nopanic
func F(a, b any) bool { return a == b }

func main() { println(F(1, 2)) }
