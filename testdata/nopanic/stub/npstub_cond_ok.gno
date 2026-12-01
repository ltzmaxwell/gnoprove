package main

import "math/overflow"

// @ requires a < 100
// @ nopanic
func F(a int64) int64 { return overflow.Add64p(a, 1) }

// @ requires a > -100
// @ nopanic
func G(a int64) int64 { return overflow.Sub64p(a, 1) }

func main() { println(F(1), G(1)) }
