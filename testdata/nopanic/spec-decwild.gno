package main

/*@
pure func Loop(n int) bool
  ensures false
  decreases _
{
  Loop(n)
}
@*/

// @ nopanic
func F() int {
	// @ assert Loop(0)
	panic("boom")
}

func main() { println(F()) }
