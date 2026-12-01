package main

import "math/overflow"

// @ nopanic
func F() int64 { return overflow.Add64p(9223372036854775807, 1) }

func main() { println(F()) }
