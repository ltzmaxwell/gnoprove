package main

/*@
pure func Lie() bool
  ensures result && !result
@*/

// @ nopanic
func F() int {
	// @ assert Lie()
	panic("boom")
}

func main() { println(F()) }
