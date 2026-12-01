package main

/*@
pure func Lie() bool
  ensures result && !result
@*/

// @ nopanic
// @ requires Lie()
func F() int {
	return 0
}

func main() { println(F()) }
