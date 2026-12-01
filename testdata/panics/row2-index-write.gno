package main

func F(s []int) { s[3] = 1 }

func main() { F(make([]int, 2)) }
