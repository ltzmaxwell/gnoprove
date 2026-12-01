package main

type I interface{ M() int }

// @ nopanic
func F(i I) int { return i.M() }

func main() { println(F(nil)) }
