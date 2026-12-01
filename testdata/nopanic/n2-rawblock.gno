package main

/*@raw
assert true
@*/

// @ nopanic
func F() int { return 1 }

func main() { println(F()) }
