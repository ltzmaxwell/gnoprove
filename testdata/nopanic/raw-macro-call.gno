package main

/*@raw
define Skip() {
  assume false
}
@*/

// @ nopanic
func F() int {
	// @ raw Skip()
	panic("boom")
}

func main() { println(F()) }
