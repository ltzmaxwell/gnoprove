package main

func F(s []int) []int { return s[1:5] }

func main() { F(make([]int, 3)) }
