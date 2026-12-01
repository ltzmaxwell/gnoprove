package main

// @ nopanic
func F(n int) []int { return make([]int, n) }

func main() { println(len(F(2))) }
