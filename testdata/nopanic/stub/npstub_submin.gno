package main

import "math/overflow"

// @ nopanic
func F() int64 { return overflow.Sub64p(-9223372036854775808, 1) }

func main() { println(F()) }
