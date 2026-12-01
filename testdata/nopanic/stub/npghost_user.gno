package main

/*@
pure func f(x int) int
  ensures result > x
@*/

// @ requires f(x) > x
// @ nopanic
func F(x int) int { return x }

func main() { println(F(1)) }
