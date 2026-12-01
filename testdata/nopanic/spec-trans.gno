package main

/*@
pure func B() bool
  ensures false

pure func A() bool
  ensures false
{
  B()
}
@*/

// @ nopanic
func F() int {
	// @ assert A()
	panic("boom")
}

func main() { println(F()) }
