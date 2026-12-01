package main

// @ nopanic
func F(s []int) []int { return s[1:2] }

func main() { println(len(F([]int{1, 2, 3}))) }
