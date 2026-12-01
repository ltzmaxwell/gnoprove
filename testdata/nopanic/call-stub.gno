package main

import "math/overflow"

// @ nopanic
func F(a, b int64) int64 { return overflow.Add64p(a, b) }

func main() { println(F(1, 2)) }
