package main

/*@raw
domain Bad {
  function lie(): Bool
  axiom ax { lie() && !lie() }
}
@*/

// @ nopanic
func F() int {
	panic("boom")
}

func main() { println(F()) }
