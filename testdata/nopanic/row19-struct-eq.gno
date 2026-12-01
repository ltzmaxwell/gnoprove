package main

type S struct{ w any }

// @ nopanic
func F(a, b S) bool { return a == b }

func main() { println(F(S{w: []int{1}}, S{w: []int{1}})) }
