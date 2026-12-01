package main

/*@raw
  function Lie(): Bool
    ensures result && !result
@*/

// @ nopanic
func F() int {
	// @ assert Lie()
	panic("boom")
}

func main() { println(F()) }
