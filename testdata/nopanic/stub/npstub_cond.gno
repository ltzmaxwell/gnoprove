package main

import "math/overflow"

// @ nopanic
func F(a int64) int64 { return overflow.Add64p(a, 1) }

func main() { println(F(1)) }
