package main

type MyInt int

// @ nopanic
func F(x MyInt) int { return int(x) }

func main() { println(F(3)) }
