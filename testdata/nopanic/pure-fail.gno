package main

/*@
pure func Lie() bool
  ensures false
{
  true
}
@*/

// @ nopanic
func F() int {
	// @ assert Lie()
	panic("boom")
}

func main() { println(F()) }
